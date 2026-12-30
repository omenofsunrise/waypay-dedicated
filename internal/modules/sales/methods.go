package sales

import (
	"context"
	"database/sql"
	"net/http"

	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/sdk"
)

const methodsSQL = `ALTER TABLE sales.payments
 DROP CONSTRAINT payments_method_check,
 ADD COLUMN method_label text NOT NULL DEFAULT '',
 ADD CONSTRAINT payments_method_check CHECK(
   (method IN ('','cash','transfer','card','other') AND method_label='')
   OR (method ~ '^[a-z][a-z0-9_.-]*:[a-z][a-z0-9_-]*$' AND length(method_label) BETWEEN 1 AND 100));`

type querier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (m *module) methods(ctx context.Context, q querier) ([]sdk.PaymentMethod, error) {
	methods := []sdk.PaymentMethod{{Value: "cash", Label: "Наличными"}, {Value: "transfer", Label: "Переводом"}}
	if m.host.PaymentMethods == nil {
		return methods, nil
	}
	extra := m.host.PaymentMethods()
	if len(extra) == 0 {
		return methods, nil
	}
	rows, err := q.QueryContext(ctx, "SELECT module FROM workspace_plugins WHERE NOT enabled")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	disabled := map[string]bool{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		disabled[id] = true
	}
	for _, option := range extra {
		if !disabled[option.Module] {
			methods = append(methods, option)
		}
	}
	return methods, rows.Err()
}

func (m *module) listMethods(w http.ResponseWriter, r *http.Request) {
	methods, err := m.methods(r.Context(), m.host.DB)
	if err != nil {
		fail(w, err)
		return
	}
	httpapi.WriteJSON(w, 200, map[string]any{"items": methods})
}
