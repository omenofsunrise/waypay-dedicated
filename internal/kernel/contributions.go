package kernel

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"waypay_dedicated/internal/background"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

func (k *Kernel) paymentMethods() []sdk.PaymentMethod {
	var methods []sdk.PaymentMethod
	for _, m := range k.extensions {
		for code, label := range m.PaymentMethods {
			methods = append(methods, sdk.PaymentMethod{Module: m.Name, Value: m.Name + ":" + code, Label: label})
		}
	}
	slices.SortFunc(methods, func(a, b sdk.PaymentMethod) int { return strings.Compare(a.Value, b.Value) })
	return methods
}

// Every participant runs on the caller's connection before the outbox insert.
// Only functions from the extension's own schema may be declared.
func (k *Kernel) publish(ctx context.Context, tx *sql.Tx, event string, payload any) error {
	if tx == nil {
		return fmt.Errorf("transaction required for %s", event)
	}
	var envelope []byte
	for _, m := range k.extensions {
		function, ok := m.Transactions[event]
		if !ok {
			continue
		}
		if envelope == nil {
			actor, _ := ctx.Value(rbac.UserKey).(rbac.User)
			var err error
			envelope, err = json.Marshal(map[string]any{"event": event, "actor": actor.ID, "payload": payload})
			if err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, "LOCK TABLE workspace_plugins IN SHARE MODE"); err != nil {
				return err
			}
		}
		var disabled bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM workspace_plugins WHERE module=$1 AND NOT enabled)", m.Name).Scan(&disabled); err != nil {
			return err
		}
		if disabled {
			continue
		}
		qualified := pgx.Identifier{"ext_" + m.Name, function}.Sanitize()
		var accepted bool
		if err := tx.QueryRowContext(ctx, "SELECT "+qualified+"($1::jsonb)", string(envelope)).Scan(&accepted); err != nil {
			return fmt.Errorf("transaction handler %s for %s: %w", m.Name, event, err)
		}
		if !accepted {
			return fmt.Errorf("%w: %s", sdk.ErrTransactionRejected, m.Name)
		}
	}
	return background.Publish(ctx, tx, event, payload)
}
