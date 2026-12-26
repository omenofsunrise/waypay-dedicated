package employees

import (
	"database/sql"
	_ "embed"
	"net/http"
	"slices"

	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

//go:embed access.sql
var accessSchema string

const (
	read   = "employees.read"
	manage = "employees.manage"
)

type Module struct {
	db          *sql.DB
	inviteURL   string
	authorize   sdk.Authorize
	permissions func() []sdk.Permission
}

func New(platform, audience string) sdk.Module {
	m := &Module{}
	if platform != "" {
		m.inviteURL = platform + "/api/v1/instances/" + audience + "/employee-invitations"
	}
	return m
}

func (m *Module) Manifest() sdk.Manifest {
	return sdk.Manifest{Name: "employees", Version: "1.0.0", Permissions: []sdk.Permission{
		{Key: read, Description: "Просмотр сотрудников"},
		{Key: manage, Description: "Управление сотрудниками и ролями"},
	}}
}

func (m *Module) Register(c *sdk.Context) error {
	m.authorize = c.Authorize
	m.db, m.permissions = c.DB, c.Permissions
	if err := c.Migrations.Register(sdk.Migration{Version: 1, Name: "employee_access", UpSQL: schema}, sdk.Migration{Version: 2, Name: "employee_rules", UpSQL: rules}, sdk.Migration{Version: 3, Name: "unify_permissions", UpSQL: unifyPermissions}, sdk.Migration{Version: 4, Name: "roles_and_rules", UpSQL: accessSchema}); err != nil {
		return err
	}
	for _, route := range []sdk.Route{
		{Method: "GET", Path: "/employees/me", Handler: m.me},
		{Method: "GET", Path: "/employees", RequiredPerm: read, Handler: m.list},
		{Method: "POST", Path: "/employees", Handler: func(w http.ResponseWriter, r *http.Request) {
			httpapi.WriteError(w, 405, "Создание сотрудников временно отключено")
		}},
		{Method: "PUT", Path: "/employees/{id}", RequiredPerm: manage, Handler: m.save},
		{Method: "PATCH", Path: "/employees/{id}/status", RequiredPerm: manage, Handler: m.status},
		{Method: "PUT", Path: "/employees/{id}/rule", Policy: &sdk.Policy{Roles: []string{"owner"}}, RequiredPerm: manage, Handler: m.rule},
		{Method: "GET", Path: "/rules", RequiredPerm: manage, Handler: m.catalog},
		{Method: "GET", Path: "/permissions", RequiredPerm: manage, Handler: m.catalog},
		{Method: "GET", Path: "/roles", RequiredPerm: manage, Handler: m.roles},
		{Method: "POST", Path: "/roles", RequiredPerm: manage, Handler: m.saveRole},
		{Method: "PUT", Path: "/roles/{name}", RequiredPerm: manage, Handler: m.saveRole},
		{Method: "DELETE", Path: "/roles/{name}", RequiredPerm: manage, Handler: m.deleteRole},
	} {
		if err := c.RegisterRoute(route); err != nil {
			return err
		}
	}
	return nil
}

func actor(r *http.Request) rbac.User {
	user, _ := r.Context().Value(rbac.UserKey).(rbac.User)
	return user
}

func (m *Module) me(w http.ResponseWriter, r *http.Request) {
	u := actor(r)
	if u.Owner || u.Local && slices.Contains(u.Roles, rbac.InstanceAdmin) {
		u.Permissions = nil
		for _, p := range m.permissions() {
			if !slices.Contains(u.Denied, p.Key) {
				u.Permissions = append(u.Permissions, p.Key)
			}
		}
	}
	httpapi.WriteJSON(w, 200, map[string]any{"user_id": u.ID, "membership_id": u.MembershipID, "owner": u.Owner, "roles": u.Roles, "permissions": u.Permissions})
}

const schema = `
CREATE TABLE employees (
 id uuid PRIMARY KEY,
 platform_user_id uuid,
 full_name text NOT NULL CHECK(btrim(full_name)<>''),
 department text NOT NULL DEFAULT '',
 position text NOT NULL DEFAULT '',
 active boolean NOT NULL DEFAULT true
);
CREATE TABLE local_roles(name text PRIMARY KEY);
INSERT INTO local_roles(name) VALUES ('admin');
CREATE TABLE employee_roles (
 employee_id uuid NOT NULL REFERENCES employees(id),
 role_name text NOT NULL REFERENCES local_roles(name),
 PRIMARY KEY(employee_id,role_name)
);
CREATE TABLE role_permissions(
 role_name text NOT NULL REFERENCES local_roles(name) ON DELETE CASCADE,
 permission text NOT NULL CHECK (permission NOT IN ('extensions.manage','employees.manage')),
 PRIMARY KEY(role_name,permission)
);`
