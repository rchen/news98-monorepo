package appapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"news98-go/internal/db"
	"news98-go/internal/httpx"
)

// morphType 是 programables.programable_type（Program::apnsDevices() 的 morphedByMany，沒有 morph map）。
const morphType = `App\Models\ApnsDevice`

// queryer 是 *sql.DB 與 *sql.Tx 共通的查詢方法。
type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// findDevice 同 ApnsDevice::where('device_id', $deviceID)->first()：沒有 device_id 時（Laravel 轉成 null）
// 比對 device_id IS NULL。
func findDevice(ctx context.Context, q queryer, deviceID string) (int64, bool, error) {
	var (
		id  int64
		err error
	)
	if deviceID == "" {
		err = q.QueryRowContext(ctx, `SELECT id FROM apns_devices WHERE device_id IS NULL ORDER BY id LIMIT 1`).Scan(&id)
	} else {
		err = q.QueryRowContext(ctx, `SELECT id FROM apns_devices WHERE device_id = $1 ORDER BY id LIMIT 1`, deviceID).Scan(&id)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return id, err == nil, err
}

// input 讀取 Laravel 的 $request->name：本文（JSON 或表單）優先，其次是 query string；
// 前後空白去掉，空字串視為沒有（TrimStrings、ConvertEmptyStringsToNull）。數字轉成字串。
func input(r *http.Request) (map[string]string, error) {
	out := map[string]string{}
	for k, v := range r.URL.Query() {
		if len(v) > 0 {
			out[k] = strings.TrimSpace(v[0])
		}
	}
	r.Body = http.MaxBytesReader(nil, r.Body, httpx.MaxBodyBytes)
	ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch {
	case ct == "application/json" || strings.HasSuffix(ct, "+json"):
		var body map[string]any
		dec := json.NewDecoder(r.Body)
		dec.UseNumber()
		if err := dec.Decode(&body); err != nil {
			return nil, err
		}
		for k, v := range body {
			switch v := v.(type) {
			case string:
				out[k] = strings.TrimSpace(v)
			case json.Number:
				out[k] = v.String()
			case nil:
				delete(out, k)
			}
		}
	case ct == "application/x-www-form-urlencoded" || ct == "multipart/form-data":
		if err := r.ParseMultipartForm(httpx.MaxBodyBytes); err != nil && !errors.Is(err, http.ErrNotMultipart) {
			return nil, err
		}
		for k, v := range r.PostForm {
			if len(v) > 0 {
				out[k] = strings.TrimSpace(v[0])
			}
		}
	}
	for k, v := range out {
		if v == "" {
			delete(out, k)
		}
	}
	return out, nil
}

// apnsDeviceToken：POST /api/v2/apns_device_token，ProgramController@apnsDeviceToken。
//
// 依 device_id 找到裝置就設為 active 並更新 registration_id，否則新增。
// registration_id 有唯一索引：Laravel 撞到時會 500，這裡先把其他列的同一個 registration_id 清空（D24）。
func (h *Handler) apnsDeviceToken(w http.ResponseWriter, r *http.Request) {
	in, err := input(r)
	if err != nil {
		httpx.BadRequest(w, "請求格式不正確")
		return
	}
	deviceID, regID := in["device_id"], in["registration_id"]
	err = db.WithTx(r.Context(), h.DB, func(tx *sql.Tx) error {
		ctx := r.Context()
		id, found, err := findDevice(ctx, tx, deviceID)
		if err != nil {
			return err
		}
		if regID != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE apns_devices SET registration_id = NULL
				WHERE registration_id = $1 AND id <> $2`, regID, id); err != nil {
				return fmt.Errorf("clear registration_id: %w", err)
			}
		}
		if found {
			_, err = tx.ExecContext(ctx, `UPDATE apns_devices SET active = true, registration_id = $1 WHERE id = $2`,
				nullIfEmpty(regID), id)
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO apns_devices (active, device_id, registration_id) VALUES (true, $1, $2)`,
			nullIfEmpty(deviceID), nullIfEmpty(regID))
		return err
	})
	if err != nil {
		httpx.InternalError(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"status": "success", "data": map[string]string{"token": "TOKEN"}})
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// syncFavorites：POST /api/v2/programs/sync_favorites。
//
// Laravel 的 ProgramController@syncFavorites 因為註解錯位，實際執行的是 subscribe 的程式：
// 依 program_id 與 device_id 切換訂閱（已訂閱就取消，回 data false；否則訂閱，回 data true），
// 任一個找不到時回 failure。iOS 送的是 device_id 與 program_ids，所以實際上都回 failure、不寫資料。
func (h *Handler) syncFavorites(w http.ResponseWriter, r *http.Request) {
	in, err := input(r)
	if err != nil {
		httpx.BadRequest(w, "請求格式不正確")
		return
	}
	failure := map[string]string{"status": "failure", "msg": "取節目或device失敗"}
	programID, perr := strconv.ParseInt(in["program_id"], 10, 64)

	var subscribed bool
	ok := false
	err = db.WithTx(r.Context(), h.DB, func(tx *sql.Tx) error {
		ctx := r.Context()
		deviceID, found, err := findDevice(ctx, tx, in["device_id"])
		if err != nil || !found || perr != nil {
			return err
		}
		// Program::find 不過濾已刪除的節目。
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM programs WHERE id = $1)`, programID).Scan(&exists); err != nil || !exists {
			return err
		}
		ok = true
		res, err := tx.ExecContext(ctx, `DELETE FROM programables
			WHERE program_id = $1 AND programable_id = $2 AND programable_type = $3`, programID, deviceID, morphType)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			return nil
		}
		subscribed = true
		_, err = tx.ExecContext(ctx, `INSERT INTO programables (program_id, programable_id, programable_type) VALUES ($1, $2, $3)`,
			programID, deviceID, morphType)
		return err
	})
	switch {
	case err != nil:
		httpx.InternalError(w, r, err)
	case !ok:
		httpx.JSON(w, http.StatusOK, failure)
	default:
		httpx.JSON(w, http.StatusOK, map[string]any{"status": "success", "data": subscribed})
	}
}

// adProgramLogs：POST /api/v2/ad/ad_program_logs，Laravel 不存資料，只回成功（iOS 收到後刪除本機的紀錄）。
func (h *Handler) adProgramLogs(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]string{"data": "success"})
}

// onlineUser：POST /api/online_user，Laravel 已停用（第一行就 return），固定回 {"success": false}。
func (h *Handler) onlineUser(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]bool{"success": false})
}
