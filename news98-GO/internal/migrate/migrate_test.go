package migrate_test

import (
	"context"
	"testing"

	"news98-go/internal/dbtest"
	"news98-go/internal/migrate"
)

func TestUpIsIdempotent(t *testing.T) {
	db := dbtest.New(t, dbtest.WithoutMigrations())
	ctx := context.Background()

	all, err := migrate.All()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) == 0 {
		t.Fatal("no migrations embedded")
	}

	first, err := migrate.Up(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != len(all) {
		t.Errorf("first run applied %d, want %d", len(first), len(all))
	}

	second, err := migrate.Up(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 0 {
		t.Errorf("second run applied %v, want none", second)
	}

	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM go_admin_sessions`).Scan(&n); err != nil {
		t.Fatalf("go_admin_sessions should exist: %v", err)
	}
}

func TestVersionsAreSorted(t *testing.T) {
	all, err := migrate.All()
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(all); i++ {
		if all[i-1].Version >= all[i].Version {
			t.Errorf("versions not strictly increasing: %s, %s", all[i-1].Version, all[i].Version)
		}
	}
}

// D17：自動編號從 1,000,000,000 起算，同時可以寫入 MySQL 同步過來的指定 id。
func TestBaselineIdentity(t *testing.T) {
	db := dbtest.New(t)
	ctx := context.Background()

	var synced, generated int64
	if err := db.QueryRowContext(ctx, `
		INSERT INTO ads (id, image, start_datetime, end_datetime)
		VALUES (5, 'ad/a.png', '2026-12-01 00:00:00', '2026-12-31 00:00:00')
		RETURNING id`).Scan(&synced); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `
		INSERT INTO ads (image, start_datetime, end_datetime)
		VALUES ('ad/b.png', '2026-12-01 00:00:00', '2026-12-31 00:00:00')
		RETURNING id`).Scan(&generated); err != nil {
		t.Fatal(err)
	}
	if synced != 5 || generated != 1_000_000_000 {
		t.Errorf("ids = %d, %d; want 5, 1000000000", synced, generated)
	}

	var isDelete bool
	var adType int
	if err := db.QueryRowContext(ctx, `SELECT is_delete, type FROM ads WHERE id = 5`).Scan(&isDelete, &adType); err != nil {
		t.Fatal(err)
	}
	if isDelete || adType != 1 {
		t.Errorf("defaults: is_delete=%v type=%d", isDelete, adType)
	}
}

func TestBaselineForeignKey(t *testing.T) {
	db := dbtest.New(t)
	_, err := db.ExecContext(context.Background(), `
		INSERT INTO programlists (weekday_id, title, emcee, image) VALUES (999, 't', 'e', '')`)
	if err == nil {
		t.Fatal("programlists.weekday_id should reference programlist_weekdays")
	}
}
