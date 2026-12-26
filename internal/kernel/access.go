package kernel

import (
	"context"
	"fmt"
)

// SyncAccess runs after migrations. Keep assignments during uninstall but
// exclude inactive declarations from authentication until their source returns.
func (k *Kernel) SyncAccess(ctx context.Context) error {
	tx, err := k.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "LOCK TABLE roles,rules IN SHARE ROW EXCLUSIVE MODE; UPDATE roles SET active=false WHERE source LIKE 'plugin:%'; UPDATE rules SET active=false"); err != nil {
		return err
	}
	sources := map[string]string{}
	for _, m := range k.extensions {
		source := "plugin:" + m.Name
		for _, role := range m.Roles {
			result, err := tx.ExecContext(ctx, `INSERT INTO roles(name,source) VALUES($1,$2)
 ON CONFLICT(name) DO UPDATE SET active=true WHERE roles.source=excluded.source`, role.Name, source)
			if err != nil {
				return err
			}
			if n, _ := result.RowsAffected(); n != 1 {
				return fmt.Errorf("role %s belongs to another source", role.Name)
			}
		}
		for _, rule := range m.Permissions {
			sources[rule.Key] = source
		}
	}
	for key, p := range k.permissions {
		source := sources[key]
		if source == "" {
			source = "core"
		}
		result, err := tx.ExecContext(ctx, `INSERT INTO rules(code,title,source) VALUES($1,$2,$3)
 ON CONFLICT(code) DO UPDATE SET title=excluded.title,active=true WHERE rules.source=excluded.source`, key, p.Description, source)
		if err != nil {
			return err
		}
		if n, _ := result.RowsAffected(); n != 1 {
			return fmt.Errorf("rule %s belongs to another source", key)
		}
	}
	return tx.Commit()
}
