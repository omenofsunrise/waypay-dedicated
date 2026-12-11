package migrator

import (
	"database/sql"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"

	"waypay_dedicated/sdk"
)

type ModuleMigrations struct {
	Module     string
	Migrations []sdk.Migration
}

type Migrator struct {
	db      *sql.DB
	mu      sync.Mutex
	pending map[string][]sdk.Migration
	order   []string
}

func New(db *sql.DB) *Migrator {
	return &Migrator{
		db:      db,
		pending: map[string][]sdk.Migration{},
	}
}

func Validate(migrations []sdk.Migration) error {
	seen := make(map[int]bool, len(migrations))
	for _, migration := range migrations {
		switch {
		case migration.Version <= 0:
			return fmt.Errorf("migration %q: version must be > 0", migration.Name)
		case seen[migration.Version]:
			return fmt.Errorf("duplicate migration version %d", migration.Version)
		case strings.TrimSpace(migration.Name) == "":
			return fmt.Errorf("migration %d: name is required", migration.Version)
		case strings.TrimSpace(migration.UpSQL) == "":
			return fmt.Errorf("migration %d: up SQL is required", migration.Version)
		}
		seen[migration.Version] = true
	}
	return nil
}

func (m *Migrator) Register(moduleName string, migrations ...sdk.Migration) error {
	return m.RegisterBatch([]ModuleMigrations{{Module: moduleName, Migrations: migrations}})
}

func (m *Migrator) RegisterBatch(batch []ModuleMigrations) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	staged := make(map[string][]sdk.Migration, len(batch))
	for _, group := range batch {
		if strings.TrimSpace(group.Module) == "" {
			return fmt.Errorf("migration module name is required")
		}
		if _, exists := staged[group.Module]; exists {
			return fmt.Errorf("migration batch contains module %q twice", group.Module)
		}
		migrations := slices.Concat(m.pending[group.Module], group.Migrations)
		if err := Validate(migrations); err != nil {
			return fmt.Errorf("module %s: %w", group.Module, err)
		}
		staged[group.Module] = migrations
	}

	for _, group := range batch {
		if _, seen := m.pending[group.Module]; !seen {
			m.order = append(m.order, group.Module)
		}
		m.pending[group.Module] = staged[group.Module]
	}
	return nil
}

func (m *Migrator) ApplyAll() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := m.ensureMigrationsTable(); err != nil {
		return err
	}

	for _, mod := range m.order {
		migs := slices.Clone(m.pending[mod])
		sort.Slice(migs, func(i, j int) bool {
			return migs[i].Version < migs[j].Version
		})

		applied, err := m.appliedVersions(mod)
		if err != nil {
			return err
		}
		for _, mig := range migs {
			if applied[mig.Version] {
				continue
			}
			if err := m.applyOne(mod, mig); err != nil {
				return fmt.Errorf("apply migration %s/%d (%s): %w",
					mod, mig.Version, mig.Name, err)
			}
		}
	}
	return nil
}

func (m *Migrator) ensureMigrationsTable() error {
	_, err := m.db.Exec(`
		CREATE TABLE IF NOT EXISTS schema_migrations (
			module     TEXT NOT NULL,
			version    INT  NOT NULL,
			name       TEXT NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now(),
			PRIMARY KEY (module, version)
		)
	`)
	return err
}

func (m *Migrator) appliedVersions(module string) (map[int]bool, error) {
	rows, err := m.db.Query(
		`SELECT version FROM schema_migrations WHERE module = $1`, module)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[int]bool{}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out[v] = true
	}
	return out, rows.Err()
}

func (m *Migrator) applyOne(module string, mig sdk.Migration) error {
	tx, err := m.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(mig.UpSQL); err != nil {
		return fmt.Errorf("up sql: %w", err)
	}
	if _, err := tx.Exec(
		`INSERT INTO schema_migrations (module, version, name) VALUES ($1, $2, $3)`,
		module, mig.Version, mig.Name,
	); err != nil {
		return fmt.Errorf("record migration: %w", err)
	}
	return tx.Commit()
}
