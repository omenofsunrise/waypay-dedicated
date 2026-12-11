package kernel

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"waypay_dedicated/internal/migrator"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

type testModule struct {
	manifest sdk.Manifest
	register func(*sdk.Context) error
}

func (m testModule) Manifest() sdk.Manifest        { return m.manifest }
func (m testModule) Register(c *sdk.Context) error { return m.register(c) }

func TestLoadAllRejectsInvalidBatch(t *testing.T) {
	migration := sdk.Migration{Version: 1, Name: "initial", UpSQL: "SELECT 1"}
	route := sdk.Route{
		Method:  http.MethodGet,
		Path:    "/persons/{id}",
		Handler: func(http.ResponseWriter, *http.Request) {},
	}
	first := testModule{
		manifest: sdk.Manifest{
			Name:        "first",
			Permissions: []sdk.Permission{{Key: "persons.read"}},
			Roles:       []sdk.Role{{Name: "viewer", Permissions: []string{"persons.read"}}},
		},
		register: func(c *sdk.Context) error {
			if err := c.Migrations.Register(migration); err != nil {
				return err
			}
			if err := c.RegisterWorker(sdk.Worker{Name: "worker", Run: func(context.Context) error { return nil }}); err != nil {
				return err
			}
			return c.RegisterRoute(route)
		},
	}
	for _, tc := range []struct {
		name      string
		wantError string
		register  func(*sdk.Context) error
		role      sdk.Role
	}{
		{
			name:      "overlapping route pattern",
			wantError: "conflicts with pattern",
			register: func(c *sdk.Context) error {
				conflict := route
				conflict.Path = "/persons/{name}"
				_ = c.RegisterRoute(conflict)
				return nil
			},
		},
		{
			name:      "unknown route permission",
			wantError: "unknown permission",
			register: func(c *sdk.Context) error {
				unknown := route
				unknown.Path, unknown.RequiredPerm = "/unknown", "unknown.read"
				return c.RegisterRoute(unknown)
			},
		},
		{
			name:      "duplicate migration version",
			wantError: "duplicate migration version",
			register: func(c *sdk.Context) error {
				_ = c.Migrations.Register(migration, migration)
				return nil
			},
		},
		{
			name:      "reserved role",
			wantError: "already registered",
			role:      sdk.Role{Name: rbac.InstanceAdmin},
		},
		{
			name:      "reserved permission grant",
			wantError: "cannot grant reserved permission",
			role:      sdk.Role{Name: "extra_admin", Permissions: []string{rbac.ManageExtensions}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine, mig := rbac.NewEngine(), migrator.New(nil)
			k := New(engine, mig, nil, t.Logf, nil)
			second := testModule{
				manifest: sdk.Manifest{Name: "second", DependsOn: []string{"first"}},
				register: tc.register,
			}
			if tc.role.Name != "" {
				second.manifest.Roles = []sdk.Role{tc.role}
			}
			err := k.LoadAll([]sdk.Module{second, first})
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("LoadAll() = %v, want %q", err, tc.wantError)
			}
			if len(k.Routes()) != 0 || len(k.Workers()) != 0 || engine.HasRole("viewer") {
				t.Fatal("invalid batch published resources")
			}
			if err := k.LoadAll([]sdk.Module{first}); err != nil {
				t.Fatalf("retry with valid module failed: %v", err)
			}
			if len(k.Routes()) != 1 || len(k.Workers()) != 1 || !engine.HasRole("viewer") {
				t.Fatal("valid module did not publish its resources")
			}
		})
	}
}
