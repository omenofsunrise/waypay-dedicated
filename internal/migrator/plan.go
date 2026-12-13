package migrator

import (
	"crypto/sha256"
	"database/sql"
	"fmt"
	"slices"

	"waypay_dedicated/sdk"
)

type step struct {
	id       sdk.MigrationID
	name     string
	sql      string
	checksum string
	after    []sdk.MigrationID
	owners   []string
}

func (m *Migrator) plan(applied map[sdk.MigrationID]sql.NullString) ([]step, error) {
	latest := make(map[string]int)
	for id := range applied {
		latest[id.Module] = max(latest[id.Module], id.Version)
	}

	var ordered []step
	byID := make(map[sdk.MigrationID]step)
	for _, module := range m.order {
		migrations := slices.Clone(m.pending[module])
		slices.SortFunc(migrations, func(a, b sdk.Migration) int { return a.Version - b.Version })
		var previous sdk.MigrationID
		for _, migration := range migrations {
			id := sdk.MigrationID{Module: module, Version: migration.Version}
			task := step{
				id: id, name: migration.Name, sql: migration.UpSQL,
				checksum: fmt.Sprintf("%x", sha256.Sum256([]byte(migration.UpSQL))),
			}
			if m.external[module] {
				task.owners = append([]string{module, "database-owner"}, migration.SchemaOwners...)
			}
			if recorded, exists := applied[id]; exists {
				if !recorded.Valid {
					return nil, fmt.Errorf("migration %s has no trusted checksum in the journal", id)
				}
				if recorded.String != task.checksum {
					return nil, fmt.Errorf("migration %s checksum mismatch: database %s, package %s", id, recorded.String, task.checksum)
				}
			} else if id.Version < latest[module] {
				return nil, fmt.Errorf("migration %s is missing from the journal before already applied version %d", id, latest[module])
			}
			if previous.Version != 0 {
				task.after = append(task.after, previous)
			}
			for _, ref := range migration.After {
				dependency, err := sdk.ParseMigrationID(ref)
				if err != nil {
					return nil, err
				}
				task.after = append(task.after, dependency)
			}
			previous = id
			ordered = append(ordered, task)
			byID[id] = task
		}
	}

	const (
		visiting = 1
		visited  = 2
	)
	state := make(map[sdk.MigrationID]int)
	var plan []step
	var visit func(step) error
	visit = func(task step) error {
		switch state[task.id] {
		case visiting:
			return fmt.Errorf("migration dependency cycle involving %s", task.id)
		case visited:
			return nil
		}

		state[task.id] = visiting
		_, alreadyApplied := applied[task.id]
		for _, id := range task.after {
			previous, inPlan := byID[id]
			stamp := applied[id]
			if !inPlan && !stamp.Valid {
				return fmt.Errorf("migration %s depends on %s, which is absent from both the plan and the verified journal", task.id, id)
			}
			if alreadyApplied && !stamp.Valid {
				return fmt.Errorf("applied migration %s depends on unapplied migration %s", task.id, id)
			}
			if inPlan {
				if err := visit(previous); err != nil {
					return err
				}
			}
		}
		state[task.id] = visited
		if !alreadyApplied {
			plan = append(plan, task)
		}
		return nil
	}
	for _, task := range ordered {
		if err := visit(task); err != nil {
			return nil, err
		}
	}
	return plan, nil
}
