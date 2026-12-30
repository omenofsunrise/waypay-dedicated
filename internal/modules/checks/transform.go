package checks

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/lib/pq"
	"waypay_dedicated/sdk"
)

// Transform hands the pipeline a copy. Callers validate the result before using it.
func Transform[T any](ctx context.Context, host *sdk.Context, name, target string, value T) (T, error) {
	if host == nil || host.HasHooks == nil || !host.HasHooks(name) {
		return value, nil
	}
	var disabled []string
	if err := host.DB.QueryRowContext(ctx, "SELECT ARRAY(SELECT module FROM workspace_plugins WHERE NOT enabled)").Scan(pq.Array(&disabled)); err != nil {
		return value, err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return value, err
	}
	result, err := host.Execute(ctx, name, sdk.Operation{Body: data, Target: target, Disabled: disabled}, func(data json.RawMessage) (json.RawMessage, error) { return data, nil })
	if err != nil {
		return value, err
	}
	// Reject partial responses. Decoding an omitted field as a zero value could
	// otherwise clear contacts or addresses on an existing record.
	var before, after map[string]json.RawMessage
	if json.Unmarshal(data, &before) != nil || json.Unmarshal(result, &after) != nil {
		return value, errors.New("expected a complete object")
	}
	for key, prior := range before {
		current, ok := after[key]
		if !ok || (string(current) == "null" && string(prior) != "null") {
			return value, errors.New("missing extension result field: " + key)
		}
	}
	return decodeResult[T](result)
}

func decodeResult[T any](data []byte) (T, error) {
	var result T
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&result) != nil || dec.Decode(new(any)) != io.EOF || bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return result, errors.New("invalid extension result")
	}
	return result, nil
}
