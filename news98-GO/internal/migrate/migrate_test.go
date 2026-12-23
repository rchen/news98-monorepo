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
