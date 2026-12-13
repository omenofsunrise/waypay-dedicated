package background

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"waypay_dedicated/sdk"
)

func testDatabase(t *testing.T, ctx context.Context) *sql.DB {
	t.Helper()
	dsn := os.Getenv("WAYPAY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("WAYPAY_TEST_DATABASE_URL is not set")
	}
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	admin := stdlib.OpenDB(*config)
	t.Cleanup(func() { admin.Close() })
	schema := pgx.Identifier{fmt.Sprintf("waypay_bg_%d", time.Now().UnixNano())}.Sanitize()
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	config.RuntimeParams["search_path"] = schema
	db := stdlib.OpenDB(*config)
	t.Cleanup(func() { db.Close() })
	return db
}

func TestPostgresOutboxRetryAndPause(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	db := testDatabase(t, ctx)
	sub := sdk.Subscription{Name: "audit/people", Event: "persons.updated.v1"}
	other := sdk.Subscription{Name: "report/people", Event: sub.Event}
	if err := Prepare(ctx, db, []sdk.Subscription{sub, other}); err != nil {
		t.Fatal(err)
	}

	publish := func(commit bool) {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err := Publish(ctx, tx, sub.Event, map[string]string{"person_id": "test"}); err != nil {
			t.Fatal(err)
		}
		if commit {
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
		}
	}
	noDelivery := func(id string) {
		t.Helper()
		if _, err := claim(ctx, db, id); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("claim for %s returned %v, want no pending delivery", id, err)
		}
	}
	publish(false)
	noDelivery(sub.Name)
	publish(true)
	first, err := claim(ctx, db, sub.Name)
	if err != nil || first.event.ID == "" || first.event.Type != sub.Event || first.attempt != 1 {
		t.Fatalf("unexpected first delivery %#v, %v", first, err)
	}
	noDelivery(sub.Name)
	independent, err := claim(ctx, db, other.Name)
	if err != nil || independent.event.ID != first.event.ID || independent.attempt != 1 {
		t.Fatalf("other subscriber received %#v, %v", independent, err)
	}
	if err := finish(ctx, db, other.Name, independent, true); err != nil {
		t.Fatal(err)
	}
	if err := finish(ctx, db, sub.Name, first, false); err != nil {
		t.Fatal(err)
	}
	noDelivery(sub.Name)

	if err := Prepare(ctx, db, []sdk.Subscription{other}); err != nil {
		t.Fatal(err)
	}
	publish(true)
	if _, err := db.ExecContext(ctx, "UPDATE event_deliveries SET next_attempt_at = clock_timestamp() WHERE event_id = $1::uuid", first.event.ID); err != nil {
		t.Fatal(err)
	}
	noDelivery(sub.Name)
	if err := Prepare(ctx, db, []sdk.Subscription{sub, other}); err != nil {
		t.Fatal(err)
	}
	seen := map[string]int64{}
	for range 2 {
		item, err := claim(ctx, db, sub.Name)
		if err != nil {
			t.Fatal(err)
		}
		seen[item.event.ID] = item.attempt
		if item.event.ID == first.event.ID {
			if err := finish(ctx, db, sub.Name, first, true); err != nil {
				t.Fatal(err)
			}
			var staleAck bool
			if err := db.QueryRowContext(ctx, `
				SELECT delivered_at IS NOT NULL FROM event_deliveries
				WHERE subscription_id = $1 AND event_id = $2::uuid
			`, sub.Name, first.event.ID).Scan(&staleAck); err != nil || staleAck {
				t.Fatalf("stale claim acknowledged delivery: %v, %v", staleAck, err)
			}
		}
		if err := finish(ctx, db, sub.Name, item, true); err != nil {
			t.Fatal(err)
		}
	}
	if len(seen) != 2 || seen[first.event.ID] != 2 {
		t.Fatalf("unexpected deliveries after resume: %v", seen)
	}
	noDelivery(sub.Name)
	otherNext, err := claim(ctx, db, other.Name)
	if err != nil || otherNext.event.ID == first.event.ID {
		t.Fatalf("acknowledged event was delivered again: %#v, %v", otherNext, err)
	}
}

func TestPostgresSingletonLease(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db := testDatabase(t, ctx)
	db.SetMaxOpenConns(1)
	if err := Prepare(ctx, db, nil); err != nil {
		t.Fatal(err)
	}

	firstStarted := make(chan struct{})
	secondStarted := make(chan struct{})
	release := make(chan struct{})
	results := make(chan error, 2)
	go func() {
		results <- WithLease(ctx, db, "persons/index", func(ctx context.Context) error {
			close(firstStarted)
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	select {
	case <-firstStarted:
	case err := <-results:
		t.Fatal(err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	go func() {
		results <- WithLease(ctx, db, "persons/index", func(context.Context) error {
			close(secondStarted)
			return nil
		})
	}()
	select {
	case <-secondStarted:
		t.Fatal("second worker acquired a lease while the first was running")
	case err := <-results:
		t.Fatal(err)
	case <-time.After(150 * time.Millisecond):
	}
	close(release)
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-secondStarted:
	default:
		t.Fatal("worker never acquired the released lease")
	}
}
