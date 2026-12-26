package rbac

type contextKey string

const UserKey contextKey = "user"

const (
	InstanceAdmin    = "admin"
	ManageExtensions = "extensions.manage"
)

type User struct {
	Department, Position string
	Denied               []string
	Local                bool
	Owner                bool
	MembershipID         string
	ID                   string
	Roles                []string
	Permissions          []string
}

type Role struct {
	Name        string
	Permissions []string
}

type Engine struct {
	roles map[string]Role
}

func NewEngine() *Engine {
	return &Engine{roles: map[string]Role{
		"worker": {Name: "worker"}, "owner": {Name: "owner"}, InstanceAdmin: {Name: InstanceAdmin, Permissions: []string{ManageExtensions}},
	}}
}

func (e *Engine) AddRole(r Role) {
	e.roles[r.Name] = r
}

func (e *Engine) HasRole(name string) bool {
	if _, ok := e.roles[name]; ok {
		return true
	}
	return false
}

func (e *Engine) Can(u User, perm string) bool {
	if contains(u.Denied, perm) {
		return false
	}
	if u.Owner {
		return true
	}
	if u.Local {
		return contains(u.Roles, InstanceAdmin) || (perm != ManageExtensions && contains(u.Permissions, perm))
	}
	if perm == ManageExtensions {
		return contains(u.Roles, InstanceAdmin)
	}
	if contains(u.Permissions, perm) {
		return true
	}

	for _, strR := range u.Roles {
		if r, ok := e.roles[strR]; ok {
			if contains(r.Permissions, perm) {
				return true
			}
		}
	}
	return false
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
