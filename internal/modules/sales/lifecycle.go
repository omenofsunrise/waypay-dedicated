package sales

import (
	"context"
	"database/sql"
	_ "embed"
	"net/http"
	"time"

	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/internal/modules/checks"
	"waypay_dedicated/internal/rbac"
)

//go:embed lifecycle.sql
var lifecycle string

// Lock the same contract row as payment registration. Check termination in
// a subsequent statement so a concurrent commit is visible after waiting.
func editable(ctx context.Context, tx *sql.Tx, id string) error {
	var found int
	if err := tx.QueryRowContext(ctx, "SELECT 1 FROM sales.contracts WHERE id=$1 FOR UPDATE", id).Scan(&found); err != nil {
		return err
	}
	return activeContract(ctx, tx, id)
}

func activeContract(ctx context.Context, tx *sql.Tx, id string) error {
	var found int
	return tx.QueryRowContext(ctx, "SELECT 1 WHERE NOT EXISTS (SELECT FROM sales.terminations WHERE contract_id=$1)", id).Scan(&found)
}

func (m *module) changeContract(w http.ResponseWriter, r *http.Request, change func(context.Context, *sql.Tx, string) error) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	id := r.PathValue("id")
	tx, err := m.host.DB.BeginTx(ctx, nil)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	if err = editable(ctx, tx, id); err == nil {
		err = change(ctx, tx, id)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (m *module) favorite(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Favorite *bool `json:"favorite"`
	}
	if httpapi.DecodeJSON(w, r, &request) != nil || request.Favorite == nil {
		httpapi.WriteError(w, 422, "Укажите отметку избранного")
		return
	}
	m.changeContract(w, r, func(ctx context.Context, tx *sql.Tx, id string) error {
		q := "DELETE FROM sales.favorites WHERE contract_id=$1"
		if *request.Favorite {
			q = "INSERT INTO sales.favorites(contract_id) VALUES($1) ON CONFLICT DO NOTHING"
		}
		_, err := tx.ExecContext(ctx, q, id)
		return err
	})
}

func (m *module) terminate(w http.ResponseWriter, r *http.Request) {
	if !checks.Allow(r.Context(), w, m.host, "sales.v1.CheckTermination", r.PathValue("id"), "", struct{}{}) {
		return
	}
	m.changeContract(w, r, func(ctx context.Context, tx *sql.Tx, id string) error {
		actor := ctx.Value(rbac.UserKey).(rbac.User).ID
		if _, err := tx.ExecContext(ctx, "INSERT INTO sales.terminations(contract_id,author) VALUES($1,$2)", id, actor); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM sales.favorites WHERE contract_id=$1", id); err != nil {
			return err
		}
		return m.host.PublishEvent(ctx, tx, "sales.terminated.v1", map[string]string{"id": id})
	})
}

func (m *module) scheduleNote(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Num  *int    `json:"num"`
		Note *string `json:"note"`
	}
	if httpapi.DecodeJSON(w, r, &request) != nil || request.Num == nil || request.Note == nil || len([]rune(*request.Note)) > 1000 {
		httpapi.WriteError(w, 422, "Проверьте номер платежа и заметку")
		return
	}
	m.changeContract(w, r, func(ctx context.Context, tx *sql.Tx, id string) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO sales.schedule_notes(contract_id,num,note,author) VALUES($1,$2,$3,$4)
 ON CONFLICT(contract_id,num) DO UPDATE SET note=excluded.note,author=excluded.author,updated_at=now()`, id, *request.Num, *request.Note, ctx.Value(rbac.UserKey).(rbac.User).ID)
		return err
	})
}
