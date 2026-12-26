package migrator

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"waypay_dedicated/sdk"
)

type MigrationApproval struct {
	SHA256 string   `json:"sha256"`
	Owners []string `json:"owners"`
}

type SQLGrant struct {
	Schema    string   `json:"schema"`
	Table     string   `json:"table"`
	Privilege string   `json:"privilege"`
	Columns   []string `json:"columns,omitempty"`
}

type ExtensionAccess struct {
	Approvals map[sdk.MigrationID]MigrationApproval
	Grants    map[string][]SQLGrant
}

var sqlIdentifier = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

func (access ExtensionAccess) approve(plan []step) error {
	for _, task := range plan {
		if len(task.owners) == 0 {
			continue
		}
		approval := access.Approvals[task.id]
		if approval.SHA256 != task.checksum {
			return fmt.Errorf("migration %s needs owner approval for SHA-256 %s", task.id, task.checksum)
		}
		for _, owner := range task.owners {
			if !slices.Contains(approval.Owners, owner) {
				return fmt.Errorf("migration %s needs approval from schema owner %s", task.id, owner)
			}
		}
	}
	return nil
}

func (access ExtensionAccess) validateRoles(ctx context.Context, conn *sql.Conn) error {
	for _, role := range slices.Sorted(maps.Keys(access.Grants)) {
		if !sqlIdentifier.MatchString(role) || strings.HasPrefix(role, "pg_") {
			return fmt.Errorf("invalid extension SQL role %q", role)
		}
		for _, grant := range access.Grants[role] {
			if err := grant.validate(); err != nil {
				return fmt.Errorf("SQL role %s: %w", role, err)
			}
		}
		var allowed bool
		err := conn.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT FROM pg_roles r
				WHERE rolname = $1 AND rolname <> current_user AND rolcanlogin
				  AND NOT (rolsuper OR rolcreaterole OR rolcreatedb OR rolreplication OR rolbypassrls)
				  AND NOT EXISTS (SELECT FROM pg_auth_members WHERE member = r.oid)
				  AND NOT EXISTS (SELECT FROM pg_database WHERE datname = current_database() AND datdba = r.oid)
				  AND NOT EXISTS (SELECT FROM pg_namespace WHERE nspowner = r.oid)
				  AND NOT EXISTS (SELECT FROM pg_class WHERE relowner = r.oid AND relpersistence <> 't')
			)
		`, role).Scan(&allowed)
		if err != nil {
			return err
		}
		if !allowed {
			return fmt.Errorf("extension SQL role %q must be an unprivileged dedicated login without role memberships or object ownership", role)
		}
	}
	return nil
}

func (g SQLGrant) validate() error {
	if !sqlIdentifier.MatchString(g.Schema) || !sqlIdentifier.MatchString(g.Table) ||
		strings.HasPrefix(g.Schema, "pg_") || g.Schema == "information_schema" ||
		g.Table == "employees" || g.Table == "employee_roles" || g.Table == "local_roles" || g.Table == "role_permissions" ||
		g.Table == "roles" || g.Table == "rules" || g.Table == "role_rules" || g.Table == "access_roles" || g.Table == "permissions" || g.Table == "employee_rules" || g.Table == "sessions" || g.Table == "requests" || g.Table == "workspace_plugins" ||
		g.Table == "schema_migrations" || g.Table == "extension_sql_grants" ||
		g.Table == "event_outbox" || g.Table == "event_subscriptions" ||
		g.Table == "event_deliveries" || g.Table == "worker_leases" || g.Table == "extension_operations" {
		return fmt.Errorf("invalid grant target %s.%s", g.Schema, g.Table)
	}
	switch g.Privilege {
	case "SELECT", "INSERT", "UPDATE":
	case "DELETE":
		if len(g.Columns) > 0 {
			return fmt.Errorf("DELETE works at table level")
		}
	default:
		return fmt.Errorf("unsupported privilege %q", g.Privilege)
	}
	seen := make(map[string]bool)
	for _, column := range g.Columns {
		if !sqlIdentifier.MatchString(column) || seen[column] {
			return fmt.Errorf("invalid or duplicate grant column %q", column)
		}
		seen[column] = true
	}
	return nil
}

func reconcileGrants(ctx context.Context, conn *sql.Conn, desired map[string][]SQLGrant) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS extension_sql_grants (role TEXT PRIMARY KEY, grants JSONB NOT NULL)
	`); err != nil {
		return err
	}

	rows, err := tx.QueryContext(ctx, `SELECT role, grants FROM extension_sql_grants ORDER BY role`)
	if err != nil {
		return err
	}
	previous := make(map[string][]SQLGrant)
	for rows.Next() {
		var role string
		var data []byte
		if err := rows.Scan(&role, &data); err != nil {
			rows.Close()
			return err
		}
		var grants []SQLGrant
		if err := json.Unmarshal(data, &grants); err != nil {
			rows.Close()
			return err
		}
		previous[role] = grants
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, role := range slices.Sorted(maps.Keys(previous)) {
		if grantsEqual(previous[role], desired[role]) {
			continue
		}
		if err := changeGrants(ctx, tx, role, previous[role], false); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM extension_sql_grants WHERE role = $1`, role); err != nil {
			return err
		}
	}
	for _, role := range slices.Sorted(maps.Keys(desired)) {
		grants := desired[role]
		if grantsEqual(previous[role], grants) {
			if err := checkGrants(ctx, tx, role, grants); err != nil {
				return err
			}
			continue
		}
		if err := changeGrants(ctx, tx, role, grants, true); err != nil {
			return err
		}
		if err := checkGrants(ctx, tx, role, grants); err != nil {
			return err
		}
		data, err := json.Marshal(grants)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO extension_sql_grants (role, grants) VALUES ($1, $2)`, role, data); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func grantsEqual(a, b []SQLGrant) bool {
	return slices.EqualFunc(a, b, func(a, b SQLGrant) bool {
		return a.Schema == b.Schema && a.Table == b.Table && a.Privilege == b.Privilege &&
			slices.Equal(a.Columns, b.Columns)
	})
}

func checkGrants(ctx context.Context, tx *sql.Tx, role string, grants []SQLGrant) error {
	rows, err := tx.QueryContext(ctx, `
		WITH relations AS (
			SELECT c.oid, n.nspname, c.relname, c.relacl
			FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname NOT LIKE 'pg\_%' AND n.nspname <> 'information_schema'
		), acl AS (
			SELECT r.nspname, r.relname, '' AS column_name, x.*
			FROM relations r CROSS JOIN LATERAL aclexplode(r.relacl) x
			UNION ALL
			SELECT r.nspname, r.relname, a.attname, x.*
			FROM relations r JOIN pg_attribute a ON a.attrelid = r.oid AND NOT a.attisdropped
			CROSS JOIN LATERAL aclexplode(a.attacl) x
		)
		SELECT nspname, relname, column_name, privilege_type, is_grantable
		FROM acl WHERE grantee = 0 OR grantee = (SELECT oid FROM pg_roles WHERE rolname = $1)
	`, role)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var schema, table, column, privilege string
		var grantable bool
		if err := rows.Scan(&schema, &table, &column, &privilege, &grantable); err != nil {
			return err
		}
		if grantable || !slices.ContainsFunc(grants, func(g SQLGrant) bool {
			return g.Schema == schema && g.Table == table && g.Privilege == privilege &&
				(len(g.Columns) == 0 || slices.Contains(g.Columns, column))
		}) {
			return fmt.Errorf("SQL role %s has an unapproved %s privilege on %s.%s (%s)", role, privilege, schema, table, column)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()

	for _, grant := range grants {
		table := pgx.Identifier{grant.Schema, grant.Table}.Sanitize()
		if len(grant.Columns) == 0 {
			var allowed bool
			if err := tx.QueryRowContext(ctx, `SELECT has_table_privilege($1, $2, $3)`, role, table, grant.Privilege).Scan(&allowed); err != nil {
				return err
			}
			if !allowed {
				return fmt.Errorf("SQL role %s did not receive %s on %s", role, grant.Privilege, table)
			}
		}
		for _, column := range grant.Columns {
			var allowed bool
			if err := tx.QueryRowContext(ctx, `SELECT has_column_privilege($1, $2, $3, $4)`, role, table, column, grant.Privilege).Scan(&allowed); err != nil {
				return err
			}
			if !allowed {
				return fmt.Errorf("SQL role %s did not receive %s on %s.%s", role, grant.Privilege, table, column)
			}
		}
	}
	return nil
}

func changeGrants(ctx context.Context, tx *sql.Tx, role string, grants []SQLGrant, enable bool) error {
	var roleExists bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT FROM pg_roles WHERE rolname = $1)`, role).Scan(&roleExists); err != nil {
		return err
	}
	if !roleExists && !enable {
		return nil
	}
	action, subject := "REVOKE", "FROM"
	if enable {
		action, subject = "GRANT", "TO"
	}
	quotedRole := pgx.Identifier{role}.Sanitize()
	schemas := make(map[string]bool)
	for _, grant := range grants {
		if err := grant.validate(); err != nil {
			return err
		}
		schemas[grant.Schema] = true
		table := pgx.Identifier{grant.Schema, grant.Table}.Sanitize()
		columns := grant.Columns
		if !enable {
			var exists bool
			if err := tx.QueryRowContext(ctx, `SELECT to_regclass($1) IS NOT NULL`, table).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				continue
			}
			if len(columns) > 0 {
				var remaining []string
				for _, column := range columns {
					err := tx.QueryRowContext(ctx, `
						SELECT EXISTS (SELECT FROM pg_attribute WHERE attrelid = to_regclass($1)
							AND attname = $2 AND NOT attisdropped)
					`, table, column).Scan(&exists)
					if err != nil {
						return err
					}
					if exists {
						remaining = append(remaining, column)
					}
				}
				if len(remaining) == 0 {
					continue
				}
				columns = remaining
			}
		}
		privilege := grant.Privilege
		if len(columns) > 0 {
			quoted := make([]string, 0, len(columns))
			for _, column := range columns {
				quoted = append(quoted, pgx.Identifier{column}.Sanitize())
			}
			privilege += " (" + strings.Join(quoted, ", ") + ")"
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("%s %s ON TABLE %s %s %s", action, privilege, table, subject, quotedRole)); err != nil {
			return fmt.Errorf("%s on %s for %s: %w", action, table, role, err)
		}
	}
	for _, schema := range slices.Sorted(maps.Keys(schemas)) {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT FROM pg_namespace WHERE nspname = $1)`, schema).Scan(&exists); err != nil {
			return err
		}
		if !exists && !enable {
			continue
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("%s USAGE ON SCHEMA %s %s %s", action, pgx.Identifier{schema}.Sanitize(), subject, quotedRole)); err != nil {
			return err
		}
	}
	return nil
}
