package kernel

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"waypay_dedicated/internal/migrator"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

func TestHooksRunInOrderAndApplyErrorPolicy(t *testing.T) {
	k := New(rbac.NewEngine(), migrator.New(nil), nil, func(string, ...any) {}, nil)
	var order []string
	var abort bool
	makeHook := func(name string, priority int, policy sdk.HookErrorPolicy, result json.RawMessage, err error) sdk.Hook {
		return sdk.Hook{
			Name: name, Point: "owner.v1.BeforeWrite", Order: priority, OnError: policy,
			Handle: func(_ context.Context, input json.RawMessage) (json.RawMessage, error) {
				order = append(order, name)
				if name == "skip" {
					input[0] = '!'
				}
				if name == "finish" && string(input) != `"first"` {
					t.Fatalf("failed hook changed the input: %q", input)
				}
				if name == "finish" && abort {
					return nil, errors.New("stopped")
				}
				return result, err
			},
		}
	}
	owner := testModule{
		manifest: sdk.Manifest{Name: "owner"},
		register: func(ctx *sdk.Context) error { return ctx.DeclareHook("owner.v1.BeforeWrite") },
	}
	extension := testModule{
		manifest: sdk.Manifest{Name: "extension", DependsOn: []string{"owner"}},
		register: func(ctx *sdk.Context) error {
			for _, hook := range []sdk.Hook{
				makeHook("finish", 20, sdk.AbortOnHookError, json.RawMessage(`"finished"`), nil),
				makeHook("skip", 10, sdk.ContinueOnHookError, nil, errors.New("unavailable")),
				makeHook("first", 10, sdk.AbortOnHookError, json.RawMessage(`"first"`), nil),
			} {
				if err := ctx.RegisterHook(hook); err != nil {
					return err
				}
			}
			return nil
		},
	}
	if err := k.LoadAll([]sdk.Module{extension, owner}); err != nil {
		t.Fatal(err)
	}
	validate := func(json.RawMessage) error { return nil }
	result, err := k.runHooks(context.Background(), "owner.v1.BeforeWrite", json.RawMessage(`"start"`), validate)
	if err != nil || string(result) != `"finished"` || !slices.Equal(order, []string{"first", "skip", "finish"}) {
		t.Fatalf("got result %q, order %v, error %v", result, order, err)
	}
	abort = true
	if _, err := k.runHooks(context.Background(), "owner.v1.BeforeWrite", json.RawMessage(`"start"`), validate); err == nil {
		t.Fatal("aborting hook did not stop the command")
	}
}
