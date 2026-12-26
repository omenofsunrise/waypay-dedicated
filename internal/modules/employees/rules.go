package employees

import (
	"net/http"
	"slices"
	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/internal/rbac"
)

const rules = `
CREATE TABLE employee_rules(
 employee_id uuid REFERENCES employees,
 permission_code text CHECK(permission_code NOT IN ('employees.manage','extensions.manage')),
 effect text NOT NULL CHECK(effect IN ('allow','deny')),
 added_by text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(employee_id,permission_code)
);`

const unifyPermissions = `
ALTER TABLE local_roles RENAME TO access_roles;
CREATE TABLE permissions(
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 role_name text REFERENCES access_roles(name) ON DELETE CASCADE,
 employee_id uuid REFERENCES employees(id),
 permission text NOT NULL CHECK(permission NOT IN ('employees.manage','extensions.manage')),
 effect text NOT NULL DEFAULT 'allow' CHECK(effect IN ('allow','deny')),
 added_by text,
 created_at timestamptz NOT NULL DEFAULT now(),
 CHECK(num_nonnulls(role_name,employee_id)=1),
 CHECK(role_name IS NULL OR effect='allow'),
 CHECK(employee_id IS NULL OR added_by IS NOT NULL),
 UNIQUE(role_name,permission),
 UNIQUE(employee_id,permission)
);
INSERT INTO permissions(role_name,permission) SELECT role_name,permission FROM role_permissions;
INSERT INTO permissions(employee_id,permission,effect,added_by,created_at)
 SELECT employee_id,permission_code,effect,added_by,created_at FROM employee_rules;
DROP TABLE employee_rules, role_permissions;
COMMENT ON TABLE permissions IS 'Права роли или персональные решения сотрудника. Персональный запрет имеет приоритет.';
`

func (m *Module) rule(w http.ResponseWriter, r *http.Request) {
	u := actor(r)
	if !u.Owner {
		httpapi.WriteError(w, 403, "Доступно только владельцу")
		return
	}
	var input struct{ Permission, Effect string }
	if httpapi.DecodeJSON(w, r, &input) != nil || !slices.Contains([]string{"allow", "deny", "inherit"}, input.Effect) || input.Permission == manage || input.Permission == rbac.ManageExtensions {
		httpapi.WriteError(w, 400, "Проверьте правило")
		return
	}
	known := false
	for _, p := range m.permissions() {
		if input.Permission == p.Key {
			known = true
			break
		}
	}
	if !known {
		httpapi.WriteError(w, 400, "Неизвестное право")
		return
	}
	var err error
	if input.Effect == "inherit" {
		_, err = m.db.ExecContext(r.Context(), "DELETE FROM employee_rules WHERE employee_id=$1 AND rule_code=$2", r.PathValue("id"), input.Permission)
	} else {
		_, err = m.db.ExecContext(r.Context(), `INSERT INTO employee_rules(employee_id,rule_code,effect,added_by) VALUES($1,$2,$3,$4)
 ON CONFLICT(employee_id,rule_code) DO UPDATE SET effect=excluded.effect,added_by=excluded.added_by,created_at=now()`, r.PathValue("id"), input.Permission, input.Effect, u.ID)
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(204)
}
