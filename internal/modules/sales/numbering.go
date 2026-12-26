package sales

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"waypay_dedicated/internal/httpapi"
)

type numbering struct {
	Current int64 `json:"current"`
	Minimum int64 `json:"minimum"`
}

const readNumbering = `SELECT CASE WHEN is_called THEN last_value ELSE last_value-1 END,
 COALESCE((SELECT max(number) FROM sales.contracts),0) FROM sales.contracts_number_seq`

func (m *module) numbering(w http.ResponseWriter, r *http.Request) {
	var state numbering
	if err := m.host.DB.QueryRowContext(r.Context(), readNumbering).Scan(&state.Current, &state.Minimum); err != nil {
		fail(w, err)
		return
	}
	httpapi.WriteJSON(w, 200, state)
}

func (m *module) setNumbering(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Current  *int64 `json:"current"`
		Expected *int64 `json:"expected"`
	}
	if httpapi.DecodeJSON(w, r, &request) != nil || request.Current == nil || request.Expected == nil || *request.Current < 0 || *request.Current > 9007199254740990 {
		httpapi.WriteError(w, 422, "Введите целый номер от 0 до 9007199254740990")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	tx, err := m.host.DB.BeginTx(ctx, nil)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	// Serialize changes with INSERT, which obtains its identity after locking the table.
	if _, err = tx.ExecContext(ctx, "LOCK TABLE sales.contracts IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		fail(w, err)
		return
	}
	var state numbering
	if err = tx.QueryRowContext(ctx, readNumbering).Scan(&state.Current, &state.Minimum); err != nil {
		fail(w, err)
		return
	}
	if state.Current != *request.Expected {
		httpapi.WriteError(w, 409, "Нумерация уже изменилась. Обновите данные и повторите сохранение.")
		return
	}
	if *request.Current < state.Minimum {
		httpapi.WriteError(w, 422, "Текущий номер не может быть меньше наибольшего номера договора")
		return
	}
	state.Current = *request.Current
	// RESTART is transactional. PostgreSQL requires a literal for this DDL statement.
	_, err = tx.ExecContext(ctx, "ALTER SEQUENCE sales.contracts_number_seq RESTART WITH "+strconv.FormatInt(state.Current+1, 10))
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, err)
		return
	}
	httpapi.WriteJSON(w, 200, state)
}
