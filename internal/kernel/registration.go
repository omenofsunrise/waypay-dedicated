package kernel

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strings"

	"waypay_dedicated/internal/migrator"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

type moduleRegistration struct {
	module   sdk.Module
	manifest sdk.Manifest
}

func (k *Kernel) Register(module sdk.Module) error {
	return k.LoadAll([]sdk.Module{module})
}

func (k *Kernel) LoadAll(modules []sdk.Module) error {
	byName := make(map[string]moduleRegistration, len(modules))
	for _, module := range modules {
		if module == nil {
			return errors.New("module is nil")
		}
		manifest := module.Manifest()
		name := manifest.Name
		if strings.TrimSpace(name) == "" {
			return errors.New("module name is required")
		}
		if _, exists := byName[name]; exists || k.modules[name] {
			return fmt.Errorf("module %q provided twice", name)
		}
		byName[name] = moduleRegistration{module: module, manifest: manifest}
	}
	order, err := topoSort(byName, k.modules)
	if err != nil {
		return err
	}

	permissions := maps.Clone(k.permissions)
	roles := make(map[string]rbac.Role)
	routes := slices.Clone(k.routes)
	workers := slices.Clone(k.workers)
	workerNames := make(map[string]bool, len(workers))
	for _, worker := range workers {
		workerNames[worker.Name] = true
	}
	mux := http.NewServeMux()
	for _, route := range routes {
		if err := k.addRoute(mux, route); err != nil {
			return err
		}
	}

	var batch []migrator.ModuleMigrations
	for _, name := range order {
		item := byName[name]
		for _, permission := range item.manifest.Permissions {
			if strings.TrimSpace(permission.Key) == "" {
				return fmt.Errorf("module %s: permission key is required", name)
			}
			if _, exists := permissions[permission.Key]; exists {
				return fmt.Errorf("module %s: permission %q already registered", name, permission.Key)
			}
			permissions[permission.Key] = permission
		}
		for _, role := range item.manifest.Roles {
			if strings.TrimSpace(role.Name) == "" {
				return fmt.Errorf("module %s: role name is required", name)
			}
			if _, exists := roles[role.Name]; exists || k.rbac.HasRole(role.Name) {
				return fmt.Errorf("module %s: role %q already registered", name, role.Name)
			}
			for _, key := range role.Permissions {
				if key == rbac.ManageExtensions {
					return fmt.Errorf("module %s: role %q cannot grant reserved permission %q", name, role.Name, key)
				}
				if _, exists := permissions[key]; !exists {
					return fmt.Errorf("module %s: role %q references unknown permission %q", name, role.Name, key)
				}
			}
			roles[role.Name] = rbac.Role{Name: role.Name, Permissions: slices.Clone(role.Permissions)}
		}

		migrations := &migrationFacade{}
		var registrationErr error
		recordError := func(err error) {
			if err != nil && registrationErr == nil {
				registrationErr = err
			}
		}
		ctx := &sdk.Context{
			DB:         k.db,
			Log:        k.log,
			Migrations: migrations,
			RegisterRoute: func(route sdk.Route) (err error) {
				defer func() { recordError(err) }()
				if route.RequiredPerm != "" {
					if _, exists := permissions[route.RequiredPerm]; !exists {
						return fmt.Errorf("route %s %s references unknown permission %q", route.Method, route.Path, route.RequiredPerm)
					}
				}
				if err := k.addRoute(mux, route); err != nil {
					return err
				}
				routes = append(routes, route)
				return nil
			},
			RegisterWorker: func(worker sdk.Worker) (err error) {
				defer func() { recordError(err) }()
				switch {
				case strings.TrimSpace(worker.Name) == "":
					return errors.New("worker name is required")
				case worker.Run == nil:
					return fmt.Errorf("worker %q has nil Run", worker.Name)
				case workerNames[worker.Name]:
					return fmt.Errorf("worker %q already registered", worker.Name)
				}
				workerNames[worker.Name] = true
				workers = append(workers, worker)
				return nil
			},
		}
		if err := item.module.Register(ctx); err != nil {
			return fmt.Errorf("module %s register: %w", name, err)
		}
		if err := errors.Join(registrationErr, migrations.err); err != nil {
			return fmt.Errorf("module %s register: %w", name, err)
		}
		if len(migrations.pending) > 0 {
			batch = append(batch, migrator.ModuleMigrations{Module: name, Migrations: migrations.pending})
		}
	}

	if err := k.migrator.RegisterBatch(batch); err != nil {
		return err
	}
	for _, role := range roles {
		k.rbac.AddRole(role)
	}
	k.mux, k.permissions, k.routes, k.workers = mux, permissions, routes, workers
	for _, name := range order {
		k.modules[name] = true
		k.log("module registered", "name", name, "version", byName[name].manifest.Version)
	}
	return nil
}

func (k *Kernel) addRoute(mux *http.ServeMux, route sdk.Route) (err error) {
	switch route.Method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return fmt.Errorf("invalid method %q for route %s", route.Method, route.Path)
	}
	if !strings.HasPrefix(route.Path, "/") {
		return fmt.Errorf("route path must start with '/': %q", route.Path)
	}
	if route.Handler == nil {
		return fmt.Errorf("route %s %s: nil handler", route.Method, route.Path)
	}

	handler := route.Handler
	if route.RequiredPerm != "" {
		handler = k.requirePerm(route.RequiredPerm, handler)
	}
	defer func() {
		if failure := recover(); failure != nil {
			err = fmt.Errorf("route %s %s: %v", route.Method, route.Path, failure)
		}
	}()
	mux.HandleFunc(route.Method+" "+route.Path, k.withAuth(handler))
	return nil
}

func topoSort(modules map[string]moduleRegistration, loaded map[string]bool) ([]string, error) {
	const (
		visiting = 1
		visited  = 2
	)
	state := make(map[string]int, len(modules))
	order := make([]string, 0, len(modules))

	var visit func(string) error
	visit = func(name string) error {
		if loaded[name] {
			return nil
		}
		item, exists := modules[name]
		if !exists {
			return fmt.Errorf("unknown dependency %q", name)
		}
		switch state[name] {
		case visited:
			return nil
		case visiting:
			return fmt.Errorf("dependency cycle involving %q", name)
		}
		state[name] = visiting
		for _, dependency := range item.manifest.DependsOn {
			if err := visit(dependency); err != nil {
				return fmt.Errorf("module %s depends on %s: %w", name, dependency, err)
			}
		}
		state[name] = visited
		order = append(order, name)
		return nil
	}

	names := make([]string, 0, len(modules))
	for name := range modules {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if err := visit(name); err != nil {
			return nil, err
		}
	}
	return order, nil
}
