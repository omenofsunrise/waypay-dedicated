package kernel

import (
	"slices"

	"waypay_dedicated/internal/migrator"
	"waypay_dedicated/sdk"
)

type migrationFacade struct {
	pending []sdk.Migration
	err     error
}

func (f *migrationFacade) Register(migrations ...sdk.Migration) error {
	if f.err != nil {
		return f.err
	}
	pending := slices.Concat(f.pending, migrations)
	if err := migrator.Validate(pending); err != nil {
		f.err = err
		return err
	}
	f.pending = pending
	return nil
}
