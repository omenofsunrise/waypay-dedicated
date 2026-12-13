package background

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

func WithLease(ctx context.Context, db *sql.DB, id string, run func(context.Context) error) (err error) {
	var token string
	for {
		err := db.QueryRowContext(ctx, `
			INSERT INTO worker_leases (id, token, expires_at)
			VALUES ($1, gen_random_uuid(), clock_timestamp() + INTERVAL '30 seconds')
			ON CONFLICT (id) DO UPDATE
			SET token = EXCLUDED.token, expires_at = clock_timestamp() + INTERVAL '30 seconds'
			WHERE worker_leases.expires_at <= clock_timestamp()
			RETURNING token::text
		`, id).Scan(&token)
		if err == nil {
			break
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err := Wait(ctx, time.Second); err != nil {
			return err
		}
	}
	defer func() {
		release, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		_, releaseErr := db.ExecContext(release, `DELETE FROM worker_leases WHERE id = $1 AND token = $2::uuid`, id, token)
		err = errors.Join(err, releaseErr)
	}()

	leaseCtx, cancel := context.WithCancelCause(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-leaseCtx.Done():
				return
			case <-ticker.C:
				if err := renewLease(leaseCtx, db, id, token); err != nil {
					cancel(fmt.Errorf("renew worker lease: %w", err))
					return
				}
			}
		}
	}()
	defer func() {
		cancel(nil)
		<-done
	}()
	err = run(leaseCtx)
	if cause := context.Cause(leaseCtx); cause != nil && ctx.Err() == nil {
		return errors.Join(err, cause)
	}
	return err
}

func renewLease(ctx context.Context, db *sql.DB, id, token string) error {
	renew, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	result, err := db.ExecContext(renew, `
		UPDATE worker_leases SET expires_at = clock_timestamp() + INTERVAL '30 seconds'
		WHERE id = $1 AND token = $2::uuid AND expires_at > clock_timestamp()
	`, id, token)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return errors.New("worker lease was lost")
	}
	return err
}
