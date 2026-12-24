package kernel

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"waypay_dedicated/sdk"
)

func (k *Kernel) runHooks(ctx context.Context, point string, input json.RawMessage, validate func(json.RawMessage) error) (json.RawMessage, error) {
	hooks, exists := k.hooks[point]
	if !exists {
		return nil, fmt.Errorf("unknown hook point %q", point)
	}
	return k.apply(ctx, point, hooks, input, validate)
}

func (k *Kernel) apply(ctx context.Context, point string, hooks []sdk.Hook, input json.RawMessage, validate func(json.RawMessage) error) (json.RawMessage, error) {
	for _, hook := range hooks {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		next, err := callHook(ctx, hook, bytes.Clone(input))
		if err == nil && !json.Valid(next) {
			err = fmt.Errorf("invalid JSON returned")
		}
		if err == nil {
			err = validate(next)
		}
		if err != nil {
			k.log("hook failed", "point", point, "hook", hook.Name, "error", err)
			if hook.OnError == sdk.AbortOnHookError {
				return nil, fmt.Errorf("hook %s rejected the operation", hook.Name)
			}
			continue
		}
		input = next
	}
	return input, ctx.Err()
}

func callHook(ctx context.Context, hook sdk.Hook, input json.RawMessage) (output json.RawMessage, err error) {
	defer func() {
		if failure := recover(); failure != nil {
			err = fmt.Errorf("hook panicked: %v", failure)
		}
	}()
	return hook.Handle(ctx, input)
}

func ownedInteraction(module, name string) bool {
	suffix, ok := strings.CutPrefix(name, module+".")
	return ok && suffix != "" && !strings.ContainsAny(suffix, "/{} \t\r\n")
}
