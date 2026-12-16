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
	Person     *string  `json:"person_id,omitempty"`
	Name       string   `json:"full_name"`
	Department string   `json:"department"`
	Position   string   `json:"position"`
	Active     bool     `json:"active"`
	Roles      []string `json:"roles"`
}

type role struct {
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

func list[T any](w http.ResponseWriter, r *http.Request, db *sql.DB, query string, scan func(*sql.Rows, *T) error) {
	rows, err := db.QueryContext(r.Context(), query)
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
	httpapi.WriteJSON(w, 200, map[string]any{"items": items})
}

func (m *Module) list(w http.ResponseWriter, r *http.Request) {
	list(w, r, m.db, `SELECT e.id,e.platform_user_id,e.person_id,e.full_name,e.department,e.position,e.active,
 ARRAY(SELECT role_name FROM employee_roles WHERE employee_id=e.id ORDER BY role_name)
 FROM employees e ORDER BY full_name,id`, func(rows *sql.Rows, e *employee) error {
		return rows.Scan(&e.ID, &e.User, &e.Person, &e.Name, &e.Department, &e.Position, &e.Active, pq.Array(&e.Roles))
	})
}

func (m *Module) roles(w http.ResponseWriter, r *http.Request) {
	list(w, r, m.db, `SELECT name,ARRAY(SELECT permission FROM role_permissions WHERE role_name=name ORDER BY permission) FROM local_roles ORDER BY name`, func(rows *sql.Rows, item *role) error {
		if err := rows.Scan(&item.Name, pq.Array(&item.Permissions)); err != nil {
			return err
		}
		if item.Name == rbac.InstanceAdmin {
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
	if !validName(body.Name) || strings.EqualFold(body.Name, rbac.InstanceAdmin) || body.Permissions == nil {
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
		_, err = tx.ExecContext(ctx, "INSERT INTO local_roles(name) VALUES($1)", body.Name)
	} else {
		status = 200
		var found string
		err = tx.QueryRowContext(ctx, "SELECT name FROM local_roles WHERE name=$1 FOR UPDATE", body.Name).Scan(&found)
		if err == nil {
			_, err = tx.ExecContext(ctx, "DELETE FROM role_permissions WHERE role_name=$1", body.Name)
		}
	}
	if err != nil {
		fail(w, err)
		return
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO role_permissions(role_name,permission) SELECT $1,unnest($2::text[])`, body.Name, pq.Array(body.Permissions)); err != nil {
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
	result, err := m.db.ExecContext(r.Context(), "DELETE FROM local_roles WHERE name=$1 AND name<>'admin'", r.PathValue("name"))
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
	var in struct {
		Email      string   `json:"email"`
		ID         string   `json:"membership_id"`
		Person     *string  `json:"person_id"`
		Name       string   `json:"full_name"`
		Department string   `json:"department"`
		Position   string   `json:"position"`
		Roles      []string `json:"roles"`
	}
	if httpapi.DecodeJSON(w, r, &in) != nil || strings.TrimSpace(in.Name) == "" || in.Roles == nil {
		httpapi.WriteError(w, 400, "invalid_employee")
		return
	}
	if r.Method == "PUT" {
		if in.ID != "" && in.ID != r.PathValue("id") {
			httpapi.WriteError(w, 400, "membership_mismatch")
			return
		}
		in.ID = r.PathValue("id")
	}
	var issued invitation
	if in.Email != "" {
		if r.Method != "POST" || in.ID != "" || m.inviteURL == "" {
			httpapi.WriteError(w, 400, "invalid_invitation_request")
			return
		}
		if !actor(r).Owner {
			httpapi.WriteError(w, 403, "owner_required")
			return
		}
		if in.Person != nil {
			var present bool
			if err := m.db.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM persons WHERE id=$1 AND NOT is_deleted)", *in.Person).Scan(&present); err != nil {
				fail(w, err)
				return
			}
			if !present {
				httpapi.WriteError(w, 400, "invalid_person")
				return
			}
		}
		var count int
		if err := m.db.QueryRowContext(r.Context(), `SELECT count(*) FROM local_roles WHERE name=ANY($1::text[])`, pq.Array(in.Roles)).Scan(&count); err != nil {
			fail(w, err)
			return
		}
		if count != len(in.Roles) {
			httpapi.WriteError(w, 400, "invalid_roles")
			return
		}
		var code int
		issued, code = m.invite(r.Context(), in.Email, r.Header.Get("Authorization"))
		if code != 201 {
			httpapi.WriteError(w, code, "invitation_failed")
			return
		}
		in.ID = issued.ID
	}
	if in.ID == "" {
		httpapi.WriteError(w, 400, "missing_membership")
		return
	}
	ctx := r.Context()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	update := r.Method == "PUT"
	admin := false
	if update {
		admin, err = lockEmployee(ctx, tx, in.ID)
		if err != nil {
			fail(w, err)
			return
		}
	}
	if (admin || slices.Contains(in.Roles, rbac.InstanceAdmin)) && !actor(r).Owner {
		httpapi.WriteError(w, 403, "owner_required")
		return
	}
	query := `INSERT INTO employees(id,person_id,full_name,department,position) VALUES($1,$2,$3,$4,$5)`
	if update {
		query = `UPDATE employees SET person_id=$2,full_name=$3,department=$4,position=$5 WHERE id=$1`
	}
	if _, err = tx.ExecContext(ctx, query, in.ID, in.Person, in.Name, in.Department, in.Position); err != nil {
		fail(w, err)
		return
	}
	if update {
		if _, err = tx.ExecContext(ctx, "DELETE FROM employee_roles WHERE employee_id=$1", in.ID); err != nil {
			fail(w, err)
			return
		}
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO employee_roles(employee_id,role_name) SELECT $1,unnest($2::text[])`, in.ID, pq.Array(in.Roles)); err != nil {
		fail(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, err)
		return
	}
	if update {
		w.WriteHeader(204)
		return
	}
	if issued.Token != "" {
		w.Header().Set("Cache-Control", "no-store")
		httpapi.WriteJSON(w, 201, issued)
		return
	}
	httpapi.WriteJSON(w, 201, map[string]string{"membership_id": in.ID})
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
