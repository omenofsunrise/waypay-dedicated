package migrator

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"time"

	"waypay_dedicated/sdk"
)

const migrationLock int64 = 0x5741595041594d47

func (m *Migrator) ApplyAll(ctx context.Context) error {
	return m.ApplyWithAccess(ctx, ExtensionAccess{})
}

func (m *Migrator) ApplyWithAccess(ctx context.Context, access ExtensionAccess) (err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	conn, err := m.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, migrationLock); err != nil {
		discard(conn)
		return fmt.Errorf("acquire migration lock: %w", err)
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		var released bool
		releaseErr := conn.QueryRowContext(releaseCtx, `SELECT pg_advisory_unlock($1)`, migrationLock).Scan(&released)
		if releaseErr == nil && !released {
			releaseErr = errors.New("connection no longer owns the migration lock")
		}
		if releaseErr != nil {
			discard(conn)
			err = errors.Join(err, fmt.Errorf("release migration lock: %w", releaseErr))
		}
	}()

	if err := ensureJournal(ctx, conn); err != nil {
		return fmt.Errorf("prepare migration journal: %w", err)
	}
	applied, err := readJournal(ctx, conn)
	if err != nil {
		return fmt.Errorf("read migration journal: %w", err)
	}
	plan, err := m.plan(applied)
	if err != nil {
		return err
	}
	if err := access.approve(plan); err != nil {
		return err
	}
	if err := access.validateRoles(ctx, conn); err != nil {
		return fmt.Errorf("validate extension SQL roles: %w", err)
	}
	for _, task := range plan {
		if err := applyStep(ctx, conn, task); err != nil {
			return fmt.Errorf("apply migration %s (%s): %w", task.id, task.name, err)
		}
	}
	if err := reconcileGrants(ctx, conn, access.Grants); err != nil {
		return fmt.Errorf("reconcile extension SQL grants: %w", err)
	}
	return nil
}

func discard(conn *sql.Conn) {
	_ = conn.Raw(func(any) error { return driver.ErrBadConn })
}

func ensureJournal(ctx context.Context, conn *sql.Conn) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			module     TEXT NOT NULL,
			version    INT  NOT NULL,
			name       TEXT NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			checksum   TEXT NOT NULL,
			PRIMARY KEY (module, version)
		);
		ALTER TABLE schema_migrations ADD COLUMN IF NOT EXISTS checksum TEXT
	`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE schema_migrations SET checksum = $1
		WHERE module = 'persons' AND version = 1 AND name = 'create_persons' AND checksum IS NULL
	`, "a45a224ff181f9b8b191c3d893c538236b73dde6de2e9616da2048938006cb6e"); err != nil {
		return err
	}
	return tx.Commit()
}

func readJournal(ctx context.Context, conn *sql.Conn) (map[sdk.MigrationID]sql.NullString, error) {
	rows, err := conn.QueryContext(ctx, `SELECT module, version, checksum FROM schema_migrations`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	applied := make(map[sdk.MigrationID]sql.NullString)
	for rows.Next() {
		var id sdk.MigrationID
		var checksum sql.NullString
		if err := rows.Scan(&id.Module, &id.Version, &checksum); err != nil {
			return nil, err
		}
		applied[id] = checksum
	}
	return applied, rows.Err()
}

func applyStep(ctx context.Context, conn *sql.Conn, task step) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, task.sql); err != nil {
		return fmt.Errorf("up SQL: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO schema_migrations (module, version, name, checksum) VALUES ($1, $2, $3, $4)
	`, task.id.Module, task.id.Version, task.name, task.checksum); err != nil {
		return fmt.Errorf("record migration: %w", err)
	}
	return tx.Commit()
}
