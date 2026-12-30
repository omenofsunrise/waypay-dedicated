package employees

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/lib/pq"

	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

type employee struct {
	ID         string   `json:"membership_id"`
	User       *string  `json:"platform_user_id,omitempty"`
	Name       string   `json:"full_name"`
	Department string   `json:"department"`
	Position   string   `json:"position"`
	Active     bool     `json:"active"`
	Roles      []string `json:"roles"`
}

type role struct {
	Source      string   `json:"source,omitempty"`
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
}

func fail(w http.ResponseWriter, err error) {
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, sql.ErrNoRows):
		httpapi.WriteError(w, 404, "not_found")
	case errors.As(err, &pg) && (pg.Code == "23505" || pg.Code == "23503"):
		httpapi.WriteError(w, 409, "duplicate_or_invalid_reference")
	case errors.As(err, &pg) && (pg.Code == "22P02" || pg.Code == "23514" || pg.Code == "22021"):
		httpapi.WriteError(w, 400, "invalid_value")
	default:
		httpapi.WriteError(w, 500, "employee_database_error")
	}
}

func list[T any](w http.ResponseWriter, r *http.Request, db *sql.DB, query, countQuery string, scan func(*sql.Rows, *T) error) {
	var args []any
	var total int
	page := httpapi.ParsePage(r, 30, 100)
	paged := countQuery != "" && (r.URL.Query().Has("limit") || r.URL.Query().Has("offset"))
	if paged {
		if err := db.QueryRowContext(r.Context(), countQuery).Scan(&total); err != nil {
			fail(w, err)
			return
		}
		query += " LIMIT $1 OFFSET $2"
		args = []any{page.Limit, page.Offset}
	}
	rows, err := db.QueryContext(r.Context(), query, args...)
	if err != nil {
		fail(w, err)
		return
	}
	defer rows.Close()
	items := make([]T, 0)
	for rows.Next() {
		var item T
		if err := scan(rows, &item); err != nil {
			fail(w, err)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		fail(w, err)
		return
	}
	if paged {
		httpapi.WriteList(w, items, total, page)
		return
	}
	httpapi.WriteJSON(w, 200, map[string]any{"items": items})
}

func (m *Module) list(w http.ResponseWriter, r *http.Request) {
	list(w, r, m.db, `SELECT e.id,e.platform_user_id,e.full_name,e.department,e.position,e.active,
 ARRAY(SELECT role_name FROM employee_roles WHERE employee_id=e.id ORDER BY role_name)
 FROM employees e ORDER BY full_name,id`, "SELECT count(*) FROM employees", func(rows *sql.Rows, e *employee) error {
		err := rows.Scan(&e.ID, &e.User, &e.Name, &e.Department, &e.Position, &e.Active, pq.Array(&e.Roles))
		if err != nil {
			return err
		}
		attrs := sdk.Attributes{Resource: map[string]string{"membership_id": e.ID, "department": e.Department}}
		self := sdk.Policy{Conditions: []sdk.Condition{{Attribute: "subject.membership_id", Op: "eq", Other: "resource.membership_id"}}}
		if !m.authorize(r.Context(), self, attrs) && !m.authorize(r.Context(), sdk.Policy{Rules: []string{manage}}, attrs) {
			e.User = nil
		}
		return nil
	})
}

func (m *Module) roles(w http.ResponseWriter, r *http.Request) {
	list(w, r, m.db, `SELECT name,source,ARRAY(SELECT rule_code FROM role_rules JOIN rules ON code=rule_code AND active WHERE role_name=name ORDER BY rule_code) FROM roles WHERE active ORDER BY name`, "", func(rows *sql.Rows, item *role) error {
		if err := rows.Scan(&item.Name, &item.Source, pq.Array(&item.Permissions)); err != nil {
			return err
		}
		if item.Name == "owner" || item.Name == rbac.InstanceAdmin {
			for _, p := range m.permissions() {
				item.Permissions = append(item.Permissions, p.Key)
			}
		}
		return nil
	})
}

func (m *Module) catalog(w http.ResponseWriter, r *http.Request) {
	httpapi.WriteJSON(w, 200, map[string][]sdk.Permission{"items": m.permissions()})
}

func validName(s string) bool {
	return strings.TrimSpace(s) == s && s != "" && utf8.RuneCountInString(s) <= 160 && !strings.ContainsAny(s, "/\n\r\x00") && s != "." && s != ".."
}

func (m *Module) saveRole(w http.ResponseWriter, r *http.Request) {
	var body role
	if httpapi.DecodeJSON(w, r, &body) != nil {
		httpapi.WriteError(w, 400, "invalid_role")
		return
	}
	if r.Method == "PUT" {
		if body.Name != "" && body.Name != r.PathValue("name") {
			httpapi.WriteError(w, 400, "role_name_mismatch")
			return
		}
		body.Name = r.PathValue("name")
	}
	if body.Source != "" || !validName(body.Name) || slices.Contains([]string{"owner", "admin", "worker"}, strings.ToLower(body.Name)) || body.Permissions == nil {
		httpapi.WriteError(w, 400, "invalid_role")
		return
	}
	allowed := map[string]bool{}
	for _, p := range m.permissions() {
		allowed[p.Key] = p.Key != manage && p.Key != rbac.ManageExtensions
	}
	for _, key := range body.Permissions {
		if !allowed[key] {
			httpapi.WriteError(w, 400, "invalid_permission")
			return
		}
		delete(allowed, key)
	}
	ctx := r.Context()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	status := 201
	if r.Method == "POST" {
		_, err = tx.ExecContext(ctx, "INSERT INTO roles(name) VALUES($1)", body.Name)
	} else {
		status = 200
		var found string
		err = tx.QueryRowContext(ctx, "SELECT name FROM roles WHERE name=$1 AND source='local' FOR UPDATE", body.Name).Scan(&found)
		if err == nil {
			_, err = tx.ExecContext(ctx, "DELETE FROM role_rules WHERE role_name=$1", body.Name)
		}
	}
	if err != nil {
		fail(w, err)
		return
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO role_rules(role_name,rule_code) SELECT $1,unnest($2::text[])`, body.Name, pq.Array(body.Permissions)); err != nil {
		fail(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, err)
		return
	}
	httpapi.WriteJSON(w, status, body)
}

func (m *Module) deleteRole(w http.ResponseWriter, r *http.Request) {
	result, err := m.db.ExecContext(r.Context(), "DELETE FROM roles WHERE name=$1 AND source='local'", r.PathValue("name"))
	if err != nil {
		fail(w, err)
		return
	}
	if n, _ := result.RowsAffected(); n == 0 {
		fail(w, sql.ErrNoRows)
		return
	}
	w.WriteHeader(204)
}

func lockEmployee(ctx context.Context, tx *sql.Tx, id string) (bool, error) {
	var found string
	if err := tx.QueryRowContext(ctx, `SELECT id FROM employees WHERE id=$1 FOR UPDATE`, id).Scan(&found); err != nil {
		return false, err
	}
	var admin bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM employee_roles WHERE employee_id=$1 AND role_name='admin')`, id).Scan(&admin)
	return admin, err
}

func (m *Module) save(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		w.WriteHeader(405)
		return
	}
	var in struct {
		ID         string   `json:"membership_id"`
		Name       string   `json:"full_name"`
		Department string   `json:"department"`
		Position   string   `json:"position"`
		Roles      []string `json:"roles"`
	}
	id := r.PathValue("id")
	if httpapi.DecodeJSON(w, r, &in) != nil || strings.TrimSpace(in.Name) == "" || in.Roles == nil || (in.ID != "" && in.ID != id) {
		httpapi.WriteError(w, 400, "invalid_employee")
		return
	}
	ctx := r.Context()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	admin, err := lockEmployee(ctx, tx, id)
	if err != nil {
		fail(w, err)
		return
	}
	if slices.Contains(in.Roles, "owner") {
		httpapi.WriteError(w, 403, "owner_from_platform")
		return
	}
	if (admin || slices.Contains(in.Roles, rbac.InstanceAdmin)) && !m.authorize.CanWrite(ctx, sdk.Fields{"roles": {Roles: []string{"owner"}}}, sdk.Attributes{}, "roles") {
		httpapi.WriteError(w, 403, "owner_required")
		return
	}
	var count int
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM roles WHERE active AND name=ANY($1::text[])", pq.Array(in.Roles)).Scan(&count); err != nil {
		fail(w, err)
		return
	}
	if count != len(in.Roles) {
		httpapi.WriteError(w, 400, "invalid_roles")
		return
	}
	if _, err = tx.ExecContext(ctx, "UPDATE employees SET full_name=$2,department=$3,position=$4 WHERE id=$1", id, in.Name, in.Department, in.Position); err != nil {
		fail(w, err)
		return
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM employee_roles WHERE employee_id=$1", id); err != nil {
		fail(w, err)
		return
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO employee_roles(employee_id,role_name) SELECT $1,unnest($2::text[])", id, pq.Array(in.Roles)); err != nil {
		fail(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(204)
}

func (m *Module) status(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Active *bool `json:"active"`
	}
	if httpapi.DecodeJSON(w, r, &in) != nil || in.Active == nil {
		httpapi.WriteError(w, 400, "invalid_status")
		return
	}
	ctx, id := r.Context(), r.PathValue("id")
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	admin, err := lockEmployee(ctx, tx, id)
	if err != nil {
		fail(w, err)
		return
	}
	if admin && !actor(r).Owner {
		httpapi.WriteError(w, 403, "owner_required")
		return
	}
	if _, err := tx.ExecContext(ctx, "UPDATE employees SET active=$2 WHERE id=$1", id, *in.Active); err != nil {
		fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(204)
}
