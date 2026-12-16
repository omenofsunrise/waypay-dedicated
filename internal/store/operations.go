package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/mod/semver"

	"waypay_dedicated/internal/extensions"
)

type operation struct {
	ID string `json:"id"`
	extensions.Change
	State    string           `json:"state"`
	Detail   string           `json:"detail,omitempty"`
	Created  time.Time        `json:"created_at"`
	Previous *extensions.Lock `json:"-"`
}

const operationFields = `id::text, action, module, version, state, detail, created_at, previous`
const pending = `state NOT IN ('succeeded','failed','reverted','recovery_failed')`

func (s *Supervisor) init(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS extension_operations (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			instance TEXT NOT NULL,
			action TEXT NOT NULL,
			module TEXT NOT NULL,
			version TEXT NOT NULL,
			state TEXT NOT NULL DEFAULT 'queued',
			detail TEXT NOT NULL DEFAULT '',
			previous JSONB,
			target JSONB,
			created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
			updated_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
		);
		CREATE UNIQUE INDEX IF NOT EXISTS extension_operations_active
			ON extension_operations (instance) WHERE `+pending+`;
		CREATE INDEX IF NOT EXISTS extension_operations_history
			ON extension_operations (instance, created_at DESC)
	`)
	return err
}

func scanOperation(row *sql.Row) (operation, error) {
	var op operation
	var previous []byte
	err := row.Scan(&op.ID, &op.Action, &op.Module, &op.Version, &op.State, &op.Detail, &op.Created, &previous)
	if err == nil && previous != nil {
		err = json.Unmarshal(previous, &op.Previous)
	}
	return op, err
}

var errBusy = errors.New("another extension operation is in progress")

func (s *Supervisor) enqueue(ctx context.Context, change extensions.Change) (operation, error) {
	op, err := scanOperation(s.DB.QueryRowContext(ctx, `
		INSERT INTO extension_operations (instance, action, module, version)
		VALUES ($1,$2,$3,$4) RETURNING `+operationFields,
		s.Instance, change.Action, change.Module, change.Version))
	var dbErr *pgconn.PgError
	if errors.As(err, &dbErr) && dbErr.Code == "23505" {
		return operation{}, errBusy
	}
	return op, err
}

func (s *Supervisor) current(ctx context.Context) (operation, error) {
	return scanOperation(s.DB.QueryRowContext(ctx, `SELECT `+operationFields+` FROM extension_operations
		WHERE instance=$1 AND `+pending, s.Instance))
}

func (s *Supervisor) record(ctx context.Context, id, state, detail string) error {
	result, err := s.DB.ExecContext(ctx, `
		UPDATE extension_operations SET state=$3,detail=$4,updated_at=clock_timestamp()
		WHERE instance=$1 AND id=$2::uuid AND `+pending, s.Instance, id, state, detail)
	if err != nil {
		return err
	}
	return checkUpdated(result, id)
}

func checkUpdated(result sql.Result, id string) error {
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("operation %s is no longer active", id)
	}
	return nil
}

func (s *Supervisor) snapshot(ctx context.Context, id string, previous, target extensions.Lock) error {
	result, err := s.DB.ExecContext(ctx, `
		UPDATE extension_operations SET previous=$3::jsonb,target=$4::jsonb,state='migrating',updated_at=clock_timestamp()
		WHERE instance=$1 AND id=$2::uuid AND state='planning'`, s.Instance, id, previous, target)
	if err != nil {
		return err
	}
	return checkUpdated(result, id)
}

func (s *Supervisor) history(ctx context.Context, active extensions.Lock) (map[string]extensions.LockedExtension, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT p->>'id',p->>'version',p->>'sha256',a->>'version'
		FROM extension_operations o
		CROSS JOIN LATERAL jsonb_array_elements(o.previous->'extensions') p
		JOIN jsonb_array_elements($2::jsonb->'extensions') a
			ON p->>'id' = a->>'id' AND p->>'version' <> a->>'version'
		WHERE instance=$1 AND state='succeeded' AND o.module=p->>'id'
		ORDER BY p->>'id',created_at DESC`, s.Instance, active)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[string]extensions.LockedExtension)
	for rows.Next() {
		var entry extensions.LockedExtension
		var installed string
		if err := rows.Scan(&entry.ID, &entry.Version, &entry.SHA256, &installed); err != nil {
			return nil, err
		}
		if _, found := result[entry.ID]; !found && semver.Compare("v"+entry.Version, "v"+installed) < 0 {
			result[entry.ID] = entry
		}
	}
	return result, rows.Err()
}

func (s *Supervisor) lastSet(ctx context.Context) (extensions.Lock, error) {
	var raw []byte
	err := s.DB.QueryRowContext(ctx, `
		SELECT CASE WHEN state='succeeded' THEN target ELSE previous END
		FROM extension_operations
		WHERE instance=$1 AND state IN ('succeeded','reverted','recovery_failed')
		ORDER BY created_at DESC LIMIT 1`, s.Instance).Scan(&raw)
	if err != nil {
		return extensions.Lock{}, err
	}
	var lock extensions.Lock
	err = json.Unmarshal(raw, &lock)
	return lock, err
}
