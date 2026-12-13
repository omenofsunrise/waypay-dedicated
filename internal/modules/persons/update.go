package persons

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type updateRequest struct {
	ID    string       `json:"id"`
	Patch *UpdateInput `json:"patch"`
}

var errUpdateHook = errors.New("person update rejected by an extension hook")

func (m *Module) update(ctx context.Context, request updateRequest) (*Person, error) {
	if strings.TrimSpace(request.ID) == "" || request.Patch == nil {
		return nil, errors.New("person id and patch are required")
	}
	request.Patch.Normalize()
	if err := request.Patch.Validate(); err != nil {
		return nil, err
	}

	data, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	final := request
	_, err = m.runHooks(ctx, BeforeUpdateHook, data, func(next json.RawMessage) error {
		var output updateRequest
		decoder := json.NewDecoder(bytes.NewReader(next))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&output); err != nil {
			return err
		}
		if output.ID != request.ID || output.Patch == nil {
			return errors.New("hook must keep the original person id and return a patch")
		}
		output.Patch.Normalize()
		if err := output.Patch.Validate(); err != nil {
			return err
		}
		final = output
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errUpdateHook, err)
	}
	return m.repo.Update(ctx, final.ID, *final.Patch)
}
