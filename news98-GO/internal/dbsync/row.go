package dbsync

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Value 是一個欄位值，兩邊讀出來後轉成相同的表示，才能比較雜湊。
type Value struct {
	Valid bool // false 表示 NULL
	I     int64
	B     bool
	S     string // Str、Clock
	T     time.Time
}

// Row 是一列，順序同 Table.Columns。
type Row []Value

// canon 回傳值的標準字串（兩邊相同的資料得到相同的字串）。
func canon(k Kind, v Value) string {
	switch k {
	case Int:
		return strconv.FormatInt(v.I, 10)
	case Bool:
		if v.B {
			return "1"
		}
		return "0"
	case Time:
		return v.T.UTC().Format("2006-01-02 15:04:05.999999999")
	default:
		return v.S
	}
}

// hashRow 是整列的雜湊（sha256 的前 32 個 hex 字元）。NULL 與空字串不同。
func hashRow(t Table, r Row) string {
	h := sha256.New()
	var n [8]byte
	for i, c := range t.Columns {
		if !r[i].Valid {
			h.Write([]byte{0})
			continue
		}
		s := canon(c.Kind, r[i])
		h.Write([]byte{1})
		binary.BigEndian.PutUint64(n[:], uint64(len(s)))
		h.Write(n[:])
		h.Write([]byte(s))
	}
	return hex.EncodeToString(h.Sum(nil))[:32]
}

// rowKey 是 go_sync_rows.row_key：有主鍵時是主鍵值，沒有時是整列的雜湊。
func rowKey(t Table, r Row) string {
	if t.PK == "" {
		return hashRow(t, r)
	}
	i := t.pkIndex()
	return canon(t.Columns[i].Kind, r[i])
}

// keyArg 把 row_key 轉回主鍵的 SQL 參數。
func keyArg(t Table, key string) (any, error) {
	if t.Columns[t.pkIndex()].Kind == Int {
		return strconv.ParseInt(key, 10, 64)
	}
	return key, nil
}

// arg 把值轉成 SQL 參數。
func arg(k Kind, v Value) any {
	if !v.Valid {
		return nil
	}
	switch k {
	case Int:
		return v.I
	case Bool:
		return v.B
	case Time:
		return v.T.UTC()
	default:
		return v.S
	}
}

func args(t Table, r Row) []any {
	out := make([]any, len(t.Columns))
	for i, c := range t.Columns {
		out[i] = arg(c.Kind, r[i])
	}
	return out
}

// snapshot 是給後台看的 JSON 內容（衝突紀錄）。
func snapshot(t Table, r Row) map[string]any {
	if r == nil {
		return nil
	}
	m := make(map[string]any, len(t.Columns))
	for i, c := range t.Columns {
		v := r[i]
		switch {
		case !v.Valid:
			m[c.Name] = nil
		case c.Kind == Int:
			m[c.Name] = v.I
		case c.Kind == Bool:
			m[c.Name] = v.B
		case c.Kind == Time:
			m[c.Name] = v.T.UTC().Format(time.DateTime)
		default:
			m[c.Name] = v.S
		}
	}
	return m
}

// scanner 依欄位型別準備 Scan 的目標，再轉成 Row。
type scanner struct {
	t    Table
	dest []any
}

func newScanner(t Table) *scanner {
	s := &scanner{t: t, dest: make([]any, len(t.Columns))}
	for i, c := range t.Columns {
		switch c.Kind {
		case Int:
			s.dest[i] = new(sql.NullInt64)
		case Bool:
			s.dest[i] = new(sql.NullBool)
		case Time:
			s.dest[i] = new(sql.NullTime)
		default:
			s.dest[i] = new(sql.NullString)
		}
	}
	return s
}

func (s *scanner) scan(rows *sql.Rows) (Row, error) {
	if err := rows.Scan(s.dest...); err != nil {
		return nil, err
	}
	r := make(Row, len(s.dest))
	for i, d := range s.dest {
		switch d := d.(type) {
		case *sql.NullInt64:
			r[i] = Value{Valid: d.Valid, I: d.Int64}
		case *sql.NullBool:
			r[i] = Value{Valid: d.Valid, B: d.Bool}
		case *sql.NullTime:
			r[i] = Value{Valid: d.Valid, T: d.Time.UTC()}
		case *sql.NullString:
			r[i] = Value{Valid: d.Valid, S: d.String}
		}
	}
	return r, nil
}

// dialect 產生兩邊不同語法的 SQL。識別字一律加引號（"order"、"key" 是欄位名稱）。
type dialect struct{ mysql bool }

func (d dialect) quote(name string) string {
	if d.mysql {
		return "`" + name + "`"
	}
	return `"` + name + `"`
}

func (d dialect) ph(i int) string {
	if d.mysql {
		return "?"
	}
	return "$" + strconv.Itoa(i)
}

// selectList 是 SELECT 的欄位；TIME 轉成 "HH:MM:SS" 字串。
func (d dialect) selectList(t Table) string {
	parts := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		q := d.quote(c.Name)
		if c.Kind == Clock {
			if d.mysql {
				q = "CAST(" + q + " AS CHAR)"
			} else {
				q = q + "::text"
			}
		}
		parts[i] = q
	}
	return strings.Join(parts, ", ")
}

// matchAll 是「全部欄位相等（NULL 視為相等）」的 WHERE 條件，參數從 $start 開始。
func (d dialect) matchAll(t Table, start int) string {
	parts := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		if d.mysql {
			parts[i] = d.quote(c.Name) + " <=> " + d.ph(start+i)
		} else {
			parts[i] = d.quote(c.Name) + " IS NOT DISTINCT FROM " + d.ph(start+i)
		}
	}
	return strings.Join(parts, " AND ")
}

func (d dialect) insert(t Table) string {
	names := make([]string, len(t.Columns))
	phs := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		names[i] = d.quote(c.Name)
		phs[i] = d.ph(i + 1)
	}
	return "INSERT INTO " + d.quote(t.Name) + " (" + strings.Join(names, ", ") + ") VALUES (" + strings.Join(phs, ", ") + ")"
}

// update 的參數見 updateArgs：主鍵以外的欄位（順序同 Columns），最後是主鍵值。
func (d dialect) update(t Table) string {
	var sets []string
	n := 0
	for _, c := range t.Columns {
		if c.Name != t.PK {
			n++
			sets = append(sets, d.quote(c.Name)+" = "+d.ph(n))
		}
	}
	return "UPDATE " + d.quote(t.Name) + " SET " + strings.Join(sets, ", ") +
		" WHERE " + d.quote(t.PK) + " = " + d.ph(n+1)
}

func updateArgs(t Table, r Row, key any) []any {
	out := make([]any, 0, len(t.Columns))
	for i, c := range t.Columns {
		if c.Name != t.PK {
			out = append(out, arg(c.Kind, r[i]))
		}
	}
	return append(out, key)
}

// side 是同步的一邊。
type side struct {
	name string // "mysql"、"postgres"
	db   *sql.DB
	d    dialect
}

// scanTable 讀取整張表：key → 雜湊。沒有主鍵的表另外回傳 key → 列內容（雜湊是筆數）。
func (s side) scanTable(ctx context.Context, t Table) (map[string]string, map[string]Row, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+s.d.selectList(t)+" FROM "+s.d.quote(t.Name))
	if err != nil {
		return nil, nil, fmt.Errorf("%s: scan %s: %w", s.name, t.Name, err)
	}
	defer rows.Close()
	hashes := map[string]string{}
	var values map[string]Row
	counts := map[string]int{}
	if t.PK == "" {
		values = map[string]Row{}
	}
	sc := newScanner(t)
	for rows.Next() {
		r, err := sc.scan(rows)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: scan %s: %w", s.name, t.Name, err)
		}
		if t.PK == "" {
			k := hashRow(t, r)
			counts[k]++
			values[k] = r
			continue
		}
		hashes[rowKey(t, r)] = hashRow(t, r)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("%s: scan %s: %w", s.name, t.Name, err)
	}
	for k, n := range counts {
		hashes[k] = strconv.Itoa(n)
	}
	return hashes, values, nil
}

// fetch 依主鍵讀取多列（每批 500 筆）。
func (s side) fetch(ctx context.Context, t Table, keys []string) (map[string]Row, error) {
	out := make(map[string]Row, len(keys))
	sc := newScanner(t)
	for start := 0; start < len(keys); start += 500 {
		batch := keys[start:min(start+500, len(keys))]
		phs := make([]string, len(batch))
		params := make([]any, len(batch))
		for i, k := range batch {
			a, err := keyArg(t, k)
			if err != nil {
				return nil, err
			}
			phs[i], params[i] = s.d.ph(i+1), a
		}
		q := "SELECT " + s.d.selectList(t) + " FROM " + s.d.quote(t.Name) +
			" WHERE " + s.d.quote(t.PK) + " IN (" + strings.Join(phs, ", ") + ")"
		rows, err := s.db.QueryContext(ctx, q, params...)
		if err != nil {
			return nil, fmt.Errorf("%s: fetch %s: %w", s.name, t.Name, err)
		}
		for rows.Next() {
			r, err := sc.scan(rows)
			if err != nil {
				rows.Close()
				return nil, fmt.Errorf("%s: fetch %s: %w", s.name, t.Name, err)
			}
			out[rowKey(t, r)] = r
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, fmt.Errorf("%s: fetch %s: %w", s.name, t.Name, err)
		}
	}
	return out, nil
}

// lockRow 在交易中以 FOR UPDATE 讀取一列；不存在時回傳 nil。
func (s side) lockRow(ctx context.Context, tx *sql.Tx, t Table, key string) (Row, error) {
	a, err := keyArg(t, key)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, "SELECT "+s.d.selectList(t)+" FROM "+s.d.quote(t.Name)+
		" WHERE "+s.d.quote(t.PK)+" = "+s.d.ph(1)+" FOR UPDATE", a)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var r Row
	if rows.Next() {
		if r, err = newScanner(t).scan(rows); err != nil {
			return nil, err
		}
	}
	return r, rows.Err()
}

// lockCount 在交易中以 FOR UPDATE 計算和 r 完全相同的列數（沒有主鍵的表）。
func (s side) lockCount(ctx context.Context, tx *sql.Tx, t Table, r Row) (int, error) {
	rows, err := tx.QueryContext(ctx, "SELECT 1 FROM "+s.d.quote(t.Name)+" WHERE "+s.d.matchAll(t, 1)+" FOR UPDATE", args(t, r)...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		n++
	}
	return n, rows.Err()
}
