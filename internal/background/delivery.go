package background

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"waypay_dedicated/sdk"
)

const deliveryTimeout = 10 * time.Second

type delivery struct {
	event   sdk.Event
	attempt int64
}

func claim(ctx context.Context, db *sql.DB, id string) (delivery, error) {
	var next delivery
	err := db.QueryRowContext(ctx, `
		WITH candidate AS (
			SELECT d.event_id
			FROM event_deliveries d JOIN event_subscriptions s ON s.id = d.subscription_id
			WHERE d.subscription_id = $1 AND s.active AND d.delivered_at IS NULL
			  AND d.next_attempt_at <= now()
			ORDER BY d.next_attempt_at, d.event_id
			LIMIT 1 FOR UPDATE OF d SKIP LOCKED
		)
		UPDATE event_deliveries d
		SET attempts = attempts + 1, next_attempt_at = clock_timestamp() + INTERVAL '30 seconds'
		FROM candidate c JOIN event_outbox e ON e.id = c.event_id
		WHERE d.subscription_id = $1 AND d.event_id = c.event_id
		RETURNING e.id::text, e.event_type, e.occurred_at, e.payload, d.attempts
	`, id).Scan(&next.event.ID, &next.event.Type, &next.event.OccurredAt, &next.event.Payload, &next.attempt)
	return next, err
}

func finish(ctx context.Context, db *sql.DB, id string, next delivery, delivered bool) error {
	_, err := db.ExecContext(ctx, `
		UPDATE event_deliveries
		SET delivered_at = CASE WHEN $4 THEN clock_timestamp() ELSE NULL END,
		    next_attempt_at = clock_timestamp() + $5::bigint * INTERVAL '1 millisecond'
		WHERE subscription_id = $1 AND event_id = $2::uuid AND attempts = $3 AND delivered_at IS NULL
	`, id, next.event.ID, next.attempt, delivered, RetryDelay(next.attempt).Milliseconds())
	return err
}

func Deliver(ctx context.Context, db *sql.DB, sub sdk.Subscription, log func(string, ...any)) error {
	for ctx.Err() == nil {
		next, err := claim(ctx, db, sub.Name)
		if errors.Is(err, sql.ErrNoRows) {
			if err := Wait(ctx, time.Second); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("claim event: %w", err)
		}

		deliveryCtx, cancel := context.WithTimeout(ctx, deliveryTimeout)
		err = handle(deliveryCtx, sub, next.event)
		cancel()
		if err != nil {
			log("event delivery failed", "subscription", sub.Name, "event", next.event.ID, "attempt", next.attempt, "error", err)
		}
		finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		saveErr := finish(finishCtx, db, sub.Name, next, err == nil)
		cancel()
		if saveErr != nil {
			return fmt.Errorf("record delivery %s: %w", next.event.ID, saveErr)
		}
	}
	return ctx.Err()
}

func handle(ctx context.Context, sub sdk.Subscription, event sdk.Event) (err error) {
	defer func() {
		if failure := recover(); failure != nil {
			err = fmt.Errorf("subscriber panicked: %v", failure)
		}
	}()
	return sub.Handle(ctx, event)
}

func RetryDelay(attempt int64) time.Duration {
	return min(time.Second<<min(max(attempt-1, 0), 6), time.Minute)
}

func Wait(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ctx.Err()
	}
}
