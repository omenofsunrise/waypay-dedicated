package migrator

import (
	"database/sql"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"

	"waypay_dedicated/sdk"
)

type ModuleMigrations struct {
	Module     string
	External   bool
	Migrations []sdk.Migration
}

type Migrator struct {
	db       *sql.DB
	mu       sync.Mutex
	pending  map[string][]sdk.Migration
	order    []string
	external map[string]bool
}

func New(db *sql.DB) *Migrator {
	return &Migrator{
		db:       db,
		pending:  map[string][]sdk.Migration{},
		external: map[string]bool{},
	}
}

func Validate(migrations []sdk.Migration) error {
	seen := make(map[int]bool, len(migrations))
	for _, migration := range migrations {
		switch {
		case migration.Version <= 0 || migration.Version > math.MaxInt32:
			return fmt.Errorf("migration %q: version must be a positive 32-bit integer", migration.Name)
		case seen[migration.Version]:
			return fmt.Errorf("duplicate migration version %d", migration.Version)
		case strings.TrimSpace(migration.Name) == "":
			return fmt.Errorf("migration %d: name is required", migration.Version)
		case strings.TrimSpace(migration.UpSQL) == "":
			return fmt.Errorf("migration %d: up SQL is required", migration.Version)
		}
		refs := make(map[string]bool, len(migration.After))
		for _, ref := range migration.After {
			if _, err := sdk.ParseMigrationID(ref); err != nil {
				return fmt.Errorf("migration %d: %w", migration.Version, err)
			}
			if refs[ref] {
				return fmt.Errorf("migration %d: duplicate dependency %s", migration.Version, ref)
			}
			refs[ref] = true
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
		if group.Module == "" || strings.ContainsAny(group.Module, "/ \t\r\n") {
			return fmt.Errorf("invalid migration module name %q", group.Module)
		}
		if _, exists := staged[group.Module]; exists {
			return fmt.Errorf("migration batch contains module %q twice", group.Module)
		}
		if _, exists := m.pending[group.Module]; exists && m.external[group.Module] != group.External {
			return fmt.Errorf("migration module %q changed its registration source", group.Module)
		}
		migrations := slices.Concat(m.pending[group.Module], group.Migrations)
		if err := Validate(migrations); err != nil {
			return fmt.Errorf("module %s: %w", group.Module, err)
		}
		for index := range migrations {
			migrations[index].After = slices.Clone(migrations[index].After)
			migrations[index].SchemaOwners = slices.Clone(migrations[index].SchemaOwners)
		}
		staged[group.Module] = migrations
	}

	for _, group := range batch {
		if _, seen := m.pending[group.Module]; !seen {
			m.order = append(m.order, group.Module)
		}
		m.pending[group.Module] = staged[group.Module]
		m.external[group.Module] = group.External
	}
	return nil
}
