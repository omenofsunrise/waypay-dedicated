package kernel

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"waypay_dedicated/sdk"
)

func phases(name string) [3]string {
	prefix, suffix, _ := strings.Cut(name, ".v1.")
	return [3]string{prefix + ".v1.Before" + suffix, prefix + ".v1.Replace" + suffix, prefix + ".v1.After" + suffix}
}

func object(data json.RawMessage) error {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil || obj == nil {
		return fmt.Errorf("expected a JSON object")
	}
	return nil
}

// A provider owns the implementation, never authentication or the transaction.
// On failure we must not fall through to a second implementation of a write.
func (k *Kernel) execute(ctx context.Context, name string, op sdk.Operation, core func(json.RawMessage) (json.RawMessage, error)) (json.RawMessage, error) {
	points := phases(name)
	active := func(point string) []sdk.Hook {
		hooks := k.hooks[point]
		if len(op.Disabled) == 0 {
			return hooks
		}
		return slices.DeleteFunc(slices.Clone(hooks), func(h sdk.Hook) bool {
			module, _, _ := strings.Cut(h.Name, "/")
			return slices.Contains(op.Disabled, module)
		})
	}
	var err error
	if op.Body, err = k.apply(ctx, points[0], active(points[0]), op.Body, object); err != nil {
		return nil, err
	}
	var result json.RawMessage
	if provider := active(points[1]); len(provider) > 0 {
		data, err := json.Marshal(op)
		if err != nil {
			return nil, err
		}
		result, err = k.apply(ctx, points[1], provider, data, object)
		if err != nil {
			return nil, err
		}
	} else {
		result, err = core(op.Body)
		if err != nil {
			return nil, err
		}
	}
	return k.apply(ctx, points[2], active(points[2]), result, object)
}
