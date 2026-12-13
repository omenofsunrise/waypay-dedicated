package persons

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"waypay_dedicated/sdk"
)

const (
	PermRead         = "persons.read"
	PermCreate       = "persons.create"
	PermUpdate       = "persons.update"
	PermDelete       = "persons.delete"
	UpdateCommand    = "persons.v1.UpdatePerson"
	BeforeUpdateHook = "persons.v1.BeforeUpdate"
)

type Module struct {
	repo     *Repo
	log      func(msg string, args ...any)
	runHooks func(context.Context, string, json.RawMessage, func(json.RawMessage) error) (json.RawMessage, error)
}

func New() sdk.Module { return &Module{} }

func (m *Module) Manifest() sdk.Manifest {
	return sdk.Manifest{
		Name:    "persons",
		Version: "1.0.0",
		Permissions: []sdk.Permission{
			{Key: PermRead, Description: "Просмотр лиц"},
			{Key: PermCreate, Description: "Создание лиц"},
			{Key: PermUpdate, Description: "Изменение лиц"},
			{Key: PermDelete, Description: "Мягкое удаление лиц"},
		},
		Roles: []sdk.Role{
			{
				Name:        "persons_admin",
				Permissions: []string{PermRead, PermCreate, PermUpdate, PermDelete},
			},
			{
				Name:        "persons_operator",
				Permissions: []string{PermRead, PermCreate, PermUpdate},
			},
			{
				Name:        "persons_viewer",
				Permissions: []string{PermRead},
			},
		},
	}
}

func (m *Module) Register(ctx *sdk.Context) error {
	if ctx.DB == nil {
		return fmt.Errorf("persons: ctx.DB is nil")
	}
	m.repo = NewRepo(ctx.DB, ctx.PublishEvent)
	m.log = ctx.Log
	m.runHooks = ctx.RunHooks
	if err := ctx.DeclareHook(BeforeUpdateHook); err != nil {
		return err
	}
	if err := ctx.RegisterCommand(sdk.Command{
		Name: UpdateCommand, RequiredPerm: PermUpdate, Handler: m.handleUpdateCommand,
	}); err != nil {
		return err
	}

	if err := ctx.Migrations.Register(migrations()...); err != nil {
		return fmt.Errorf("persons: register migrations: %w", err)
	}

	routes := []sdk.Route{
		{Method: http.MethodPost, Path: "/persons", RequiredPerm: PermCreate, Handler: m.handleCreate},
		{Method: http.MethodGet, Path: "/persons", RequiredPerm: PermRead, Handler: m.handleList},
		{Method: http.MethodGet, Path: "/persons/{id}", RequiredPerm: PermRead, Handler: m.handleGet},
		{Method: http.MethodPatch, Path: "/persons/{id}", RequiredPerm: PermUpdate, Handler: m.handleUpdate},
		{Method: http.MethodDelete, Path: "/persons/{id}", RequiredPerm: PermDelete, Handler: m.handleDelete},
	}
	for _, rt := range routes {
		if err := ctx.RegisterRoute(rt); err != nil {
			return fmt.Errorf("register %s %s: %w", rt.Method, rt.Path, err)
		}
	}
	return nil
}
