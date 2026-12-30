package modules_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"waypay_dedicated/internal/kernel"
)

func testFlows(t *testing.T, k *kernel.Kernel, db *sql.DB) {
	if _, err := db.Exec("ALTER TABLE event_outbox ADD CONSTRAINT stop_flow CHECK (event_type <> 'dispatch.assigned.v1') NOT VALID"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); k.RunWorkers(ctx) }()
	defer func() { cancel(); <-done }()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var failed bool
		err := db.QueryRow(`SELECT EXISTS(SELECT FROM event_deliveries d JOIN event_outbox e ON d.event_id=e.id
 WHERE d.subscription_id='dispatch/flow.pending' AND e.payload->>'code'='pending' AND d.attempts>0 AND d.delivered_at IS NULL AND d.next_attempt_at<now()+interval '10 seconds')`).Scan(&failed)
		if err != nil {
			t.Fatal(err)
		}
		if failed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("missing failed delivery")
		}
		time.Sleep(50 * time.Millisecond)
	}
	var leaked bool
	if err := db.QueryRow("SELECT EXISTS(SELECT FROM workspace_records WHERE module='dispatch') OR EXISTS(SELECT FROM workspace_automation_runs WHERE module='dispatch' AND rule='pending')").Scan(&leaked); err != nil || leaked {
		t.Fatal("partial automation commit", err)
	}
	if _, err := db.Exec("ALTER TABLE event_outbox DROP CONSTRAINT stop_flow"); err != nil {
		t.Fatal(err)
	}
	wait := func() {
		t.Helper()
		deadline := time.Now().Add(12 * time.Second)
		for {
			var n, open, ticks int
			err := db.QueryRow(`SELECT
 (SELECT count(*) FROM event_outbox e JOIN workspace_records r ON e.payload->>'task'=r.id WHERE e.event_type='inbox.received.v1' AND r.module='dispatch'),
 (SELECT count(*) FROM event_deliveries WHERE delivered_at IS NULL AND subscription_id IN ('dispatch/flow.pending','inbox/flow.receive')),
 (SELECT count(*) FROM event_outbox WHERE event_type='dispatch.tick.v1')`).Scan(&n, &open, &ticks)
			if err != nil {
				t.Fatal(err)
			}
			if n == 2 && open == 0 && ticks >= 1 {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal(n, open, ticks)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	wait()
	if _, err := db.Exec("UPDATE event_deliveries SET delivered_at=null,next_attempt_at=now() WHERE subscription_id='dispatch/flow.pending'"); err != nil {
		t.Fatal(err)
	}
	wait()
	var records int
	if err := db.QueryRow("SELECT count(*) FROM workspace_records WHERE module='dispatch'").Scan(&records); err != nil || records != 2 {
		t.Fatal(records, err)
	}
}
