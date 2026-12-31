package checks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

type investorKey struct{}
type recordKey struct{ module, entity string }

// The ID comes from the validated sale, never from another hook's output.
type InvestorSnapshot struct {
	id       string
	versions map[recordKey]int64
}

func WithInvestor(ctx context.Context, id string) (context.Context, *InvestorSnapshot) {
	s := &InvestorSnapshot{id: id, versions: make(map[recordKey]int64)}
	return context.WithValue(ctx, investorKey{}, s), s
}

func InvestorValues(ctx context.Context, db *sql.DB, module, entity string) (json.RawMessage, error) {
	s, ok := ctx.Value(investorKey{}).(*InvestorSnapshot)
	if !ok {
		return nil, errors.New("missing investor context")
	}
	var revision int64
	var values json.RawMessage
	err := db.QueryRowContext(ctx, `SELECT revision,body->'values' FROM workspace_records
 WHERE module=$1 AND entity=$2 AND id=$3`, module, entity, s.id).Scan(&revision, &values)
	if errors.Is(err, sql.ErrNoRows) {
		values = json.RawMessage("null")
	} else if err != nil {
		return nil, err
	}
	key := recordKey{module, entity}
	if _, seen := s.versions[key]; !seen {
		s.versions[key] = revision
	}
	return values, nil
}

// Recheck under the investor lock, without keeping a transaction open during RPC.
func (s *InvestorSnapshot) Current(ctx context.Context, tx *sql.Tx) (bool, error) {
	for key, revision := range s.versions {
		var current int64
		err := tx.QueryRowContext(ctx, `SELECT coalesce((SELECT revision FROM workspace_records
 WHERE module=$1 AND entity=$2 AND id=$3),0)`, key.module, key.entity, s.id).Scan(&current)
		if err != nil || current != revision {
			return false, err
		}
	}
	return true, nil
}
