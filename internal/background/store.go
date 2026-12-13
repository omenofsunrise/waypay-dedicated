package background

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"waypay_dedicated/sdk"
)

const subscriptionLock int64 = 0x5741595041594556

func Prepare(ctx context.Context, db *sql.DB, subscriptions []sdk.Subscription) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, subscriptionLock); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS event_outbox (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			event_type TEXT NOT NULL,
			payload JSONB NOT NULL,
			occurred_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
		);
		CREATE TABLE IF NOT EXISTS event_subscriptions (
			id TEXT PRIMARY KEY,
			event_type TEXT NOT NULL,
			active BOOLEAN NOT NULL
		);
		CREATE INDEX IF NOT EXISTS event_subscriptions_type ON event_subscriptions (event_type);
		CREATE TABLE IF NOT EXISTS event_deliveries (
			subscription_id TEXT NOT NULL REFERENCES event_subscriptions (id),
			event_id UUID NOT NULL REFERENCES event_outbox (id),
			attempts BIGINT NOT NULL DEFAULT 0,
			next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
			delivered_at TIMESTAMPTZ,
			PRIMARY KEY (subscription_id, event_id)
		);
		CREATE INDEX IF NOT EXISTS event_deliveries_pending
			ON event_deliveries (subscription_id, next_attempt_at, event_id) WHERE delivered_at IS NULL;
		CREATE TABLE IF NOT EXISTS worker_leases (
			id TEXT PRIMARY KEY,
			token UUID NOT NULL,
			expires_at TIMESTAMPTZ NOT NULL
		)
	`); err != nil {
		return err
	}
	names := make([]string, 0, len(subscriptions))
	for _, sub := range subscriptions {
		result, err := tx.ExecContext(ctx, `
			INSERT INTO event_subscriptions (id, event_type, active) VALUES ($1, $2, TRUE)
			ON CONFLICT (id) DO UPDATE SET active = TRUE
			WHERE event_subscriptions.event_type = EXCLUDED.event_type
		`, sub.Name, sub.Event)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("subscription %q cannot change its event type", sub.Name)
		}
		names = append(names, sub.Name)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE event_subscriptions SET active = FALSE WHERE active AND NOT (id = ANY($1::text[]))
	`, names); err != nil {
		return err
	}
	return tx.Commit()
}

func Publish(ctx context.Context, tx *sql.Tx, event string, payload any) error {
	if tx == nil {
		return fmt.Errorf("publishing %s requires a transaction", event)
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if len(data) > 1<<20 {
		return fmt.Errorf("event %s payload exceeds 1 MiB", event)
	}
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock_shared($1)`, subscriptionLock); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		WITH event AS (
			INSERT INTO event_outbox (event_type, payload) VALUES ($1, $2::jsonb) RETURNING id
		)
		INSERT INTO event_deliveries (subscription_id, event_id)
		SELECT s.id, e.id FROM event_subscriptions s CROSS JOIN event e WHERE s.event_type = $1
	`, event, data)
	return err
}
