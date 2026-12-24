package migrator

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"waypay_dedicated/sdk"
)

func TestPostgresMigrations(t *testing.T) {
	url := os.Getenv("WAYPAY_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("WAYPAY_TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	config, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	admin := stdlib.OpenDB(*config)
	defer admin.Close()
	schema := pgx.Identifier{fmt.Sprintf("waypay_migrator_%d", time.Now().UnixNano())}.Sanitize()
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	}()

	config.RuntimeParams["search_path"] = schema
	db := stdlib.OpenDB(*config)
	defer db.Close()
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE schema_migrations (
			module TEXT NOT NULL, version INT NOT NULL, name TEXT NOT NULL, checksum TEXT NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now(), PRIMARY KEY (module, version)
		);
		CREATE TABLE persons (id INT PRIMARY KEY);
		INSERT INTO persons VALUES (1);
		INSERT INTO schema_migrations (module, version, name, checksum) VALUES ('persons', 1, 'create_persons',repeat('a',64));
	`); err != nil {
		t.Fatal(err)
	}
	first := sdk.Migration{
		Version: 1, Name: "notes", After: []string{"persons/1"},
		UpSQL:   "CREATE TABLE notes (id INT PRIMARY KEY REFERENCES persons(id)); INSERT INTO notes VALUES (1);",
		DownSQL: "DROP TABLE notes",
	}
	a, b := New(db), New(db)
	for _, m := range []*Migrator{a, b} {
		if err := m.Register("notes", first); err != nil {
			t.Fatal(err)
		}
	}

	blocker, err := admin.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Close()
	if _, err := blocker.ExecContext(ctx, "SELECT pg_advisory_lock($1)", migrationLock); err != nil {
		t.Fatal(err)
	}
	defer blocker.ExecContext(context.Background(), "SELECT pg_advisory_unlock($1)", migrationLock)
	results := make(chan error, 2)
	go func() { results <- a.ApplyAll(ctx) }()
	go func() { results <- b.ApplyAll(ctx) }()

	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		var waiters int
		if err := admin.QueryRowContext(ctx, `
			SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND NOT granted
			AND classid::bigint = $1 AND objid::bigint = $2 AND objsubid = 1
		`, migrationLock>>32, migrationLock&0xffffffff).Scan(&waiters); err != nil {
			t.Fatal(err)
		}
		if waiters == 2 {
			break
		}
		select {
		case err := <-results:
			t.Fatalf("migration returned while the advisory lock was held: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-ticker.C:
		}
	}
	if _, err := blocker.ExecContext(ctx, "SELECT pg_advisory_unlock($1)", migrationLock); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	assertState := func() {
		t.Helper()
		var rows, applied int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM notes").Scan(&rows); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM schema_migrations WHERE length(checksum) = 64").Scan(&applied); err != nil {
			t.Fatal(err)
		}
		if rows != 1 || applied != 2 {
			t.Fatalf("notes rows = %d, checksummed migrations = %d", rows, applied)
		}
	}
	assertState()

	changed := first
	changed.UpSQL = "DELETE FROM notes"
	m := New(db)
	if err := m.Register("notes", changed); err != nil {
		t.Fatal(err)
	}
	if err := m.ApplyAll(ctx); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("changed SQL returned %v", err)
	}
	failing := New(db)
	if err := failing.Register("notes", first,
		sdk.Migration{Version: 2, Name: "fails", UpSQL: "DELETE FROM notes; SELECT 1 / 0;"},
	); err != nil {
		t.Fatal(err)
	}
	if err := failing.ApplyAll(ctx); err == nil {
		t.Fatal("invalid migration applied successfully")
	}
	if err := New(db).ApplyAll(ctx); err != nil {
		t.Fatal(err)
	}
	assertState()
}
