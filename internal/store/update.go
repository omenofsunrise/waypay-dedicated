package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"golang.org/x/mod/semver"
	"waypay_dedicated/internal/extensions"
)

func (s *Supervisor) RequestVersion(ctx context.Context, id, module, from, to string) (string, error) {
	change := extensions.Change{Action: "update", Module: module, Version: to}
	if semver.Compare("v"+from, "v"+to) > 0 {
		change.Action = "rollback"
	}
	if err := change.Validate(); err != nil || !semver.IsValid("v"+from) || semver.Compare("v"+from, "v"+to) == 0 {
		return "", errors.New("invalid version change")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "LOCK TABLE extension_operations IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return "", err
	}
	var state string
	err = tx.QueryRowContext(ctx, "SELECT state FROM extension_operations WHERE id=$1 AND instance=$2 AND module=$3 AND version=$4 AND action=$5", id, s.Instance, module, to, change.Action).Scan(&state)
	if err == nil {
		return state, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	var busy bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM extension_operations WHERE instance=$1 AND "+pending+")", s.Instance).Scan(&busy); err != nil {
		return "", err
	}
	if busy {
		return "", errBusy
	}
	lock, err := extensions.Load(s.Catalog.Directory, s.Catalog.Key, s.Catalog.Policy)
	if err != nil {
		return "", err
	}
	for _, entry := range lock.Extensions {
		if entry.ID != module || entry.Version != from {
			continue
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO extension_operations(id,instance,action,module,version) VALUES($1,$2,$3,$4,$5)", id, s.Instance, change.Action, module, to); err != nil {
			return "", err
		}
		return "queued", tx.Commit()
	}
	return "", fmt.Errorf("installed version of %s has changed", module)
}
