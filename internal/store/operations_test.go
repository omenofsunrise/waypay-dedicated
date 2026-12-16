package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"waypay_dedicated/internal/extensions"
)

func TestManagementRequiresAuthentication(t *testing.T) {
	handler := new(Supervisor).routes()
	for _, path := range []string{"catalog", "operations", "operations/id"} {
		method := "GET"
		if path == "operations" {
			method = "POST"
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(method, "/extensions/api/"+path, nil))
		if w.Code != 401 {
			t.Fatalf("%s returned %d", path, w.Code)
		}
	}
}

func TestPostgresOperationRecovery(t *testing.T) {
	dsn := os.Getenv("WAYPAY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("WAYPAY_TEST_DATABASE_URL is not set")
	}
	ctx := t.Context()
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	admin := stdlib.OpenDB(*config)
	defer admin.Close()
	schema := pgx.Identifier{fmt.Sprintf("waypay_store_%d", time.Now().UnixNano())}.Sanitize()
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE")
	config.RuntimeParams["search_path"] = schema
	db := stdlib.OpenDB(*config)
	defer db.Close()
	s := &Supervisor{DB: db, Instance: "one"}
	if err := s.init(ctx); err != nil {
		t.Fatal(err)
	}
	change := extensions.Change{Action: "update", Module: "notes", Version: "2.0.0"}
	op, err := s.enqueue(ctx, change)
	if err != nil || op.ID == "" || op.State != "queued" {
		t.Fatalf("enqueue: %+v %v", op, err)
	}
	if _, err := s.enqueue(ctx, change); !errors.Is(err, errBusy) {
		t.Fatalf("second operation: %v", err)
	}
	other := &Supervisor{DB: db, Instance: "two"}
	if _, err := other.current(ctx); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("other instance: %v", err)
	}
	if err := s.record(ctx, op.ID, "planning", ""); err != nil {
		t.Fatal(err)
	}
	versions := func(v string) extensions.Lock {
		return extensions.Lock{Format: 1, Platform: extensions.HostPlatform(), Extensions: []extensions.LockedExtension{{ID: "notes", Version: v, SHA256: strings.Repeat("a", 64)}}}
	}
	previous, target := versions("1.0.0"), versions("2.0.0")
	if err := s.snapshot(ctx, op.ID, previous, target); err != nil {
		t.Fatal(err)
	}
	restarted := &Supervisor{DB: db, Instance: s.Instance}
	saved, err := restarted.current(ctx)
	if err != nil || saved.State != "migrating" || saved.Previous == nil || saved.Previous.Digest() != previous.Digest() {
		t.Fatalf("snapshot: %+v %v", saved, err)
	}
	if err := restarted.record(ctx, op.ID, "succeeded", ""); err != nil {
		t.Fatal(err)
	}
	if state, err := restarted.RequestVersion(ctx, op.ID, "notes", "1.0.0", "2.0.0"); err != nil || state != "succeeded" {
		t.Fatalf("replayed update: %v %v", state, err)
	}
	if err := s.record(ctx, op.ID, "failed", "stale update"); err == nil {
		t.Fatal("overwrote completed operation")
	}
	last, err := restarted.lastSet(ctx)
	if err != nil || last.Digest() != target.Digest() {
		t.Fatalf("saved active set: %+v %v", last, err)
	}
	history, err := s.history(ctx, target)
	if err != nil || history["notes"] != previous.Extensions[0] {
		t.Fatalf("history: %v %v", history, err)
	}
	history, err = s.history(ctx, versions("0.9.0"))
	if err != nil || len(history) > 0 {
		t.Fatalf("rollback offered newer version: %v %v", history, err)
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.SetPathValue("id", op.ID)
	w := httptest.NewRecorder()
	restarted.status(w, r)
	var status operation
	if json.Unmarshal(w.Body.Bytes(), &status) != nil || status.State != "succeeded" || status.ID != op.ID || strings.Contains(w.Body.String(), "sha256") {
		t.Fatalf("status: %s", w.Body)
	}
	w = httptest.NewRecorder()
	other.status(w, r)
	if w.Code != 404 {
		t.Fatalf("other instance returned %d", w.Code)
	}
}
