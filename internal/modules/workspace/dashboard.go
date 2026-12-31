package workspace

import (
	"encoding/json"
	"net/http"
	"regexp"

	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/internal/rbac"
)

const dashboardSchema = `CREATE TABLE workspace_dashboards (
 user_id text PRIMARY KEY,
 layout jsonb NOT NULL CHECK (jsonb_typeof(layout)='array')
);`

type widgetPosition struct {
	ID     string `json:"id"`
	Size   string `json:"size"`
	Hidden bool   `json:"hidden"`
}

var widgetID = regexp.MustCompile(`^[a-z][a-z0-9._:-]{0,255}$`)

func validLayout(layout []widgetPosition) bool {
	if layout == nil || len(layout) > 512 {
		return false
	}
	seen := make(map[string]bool, len(layout))
	for _, item := range layout {
		if seen[item.ID] || !widgetID.MatchString(item.ID) {
			return false
		}
		seen[item.ID] = true
		switch item.Size {
		case "small", "medium", "half", "full":
		default:
			return false
		}
	}
	return true
}

func (m *module) dashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, ok := ctx.Value(rbac.UserKey).(rbac.User)
	if !ok || actor.ID == "" {
		httpapi.WriteError(w, 401, "Доступ закрыт")
		return
	}
	if r.Method == http.MethodGet {
		var layout json.RawMessage
		if err := m.db.QueryRowContext(ctx, `SELECT coalesce((SELECT layout FROM workspace_dashboards WHERE user_id=$1),'[]'::jsonb)`, actor.ID).Scan(&layout); err != nil {
			httpapi.WriteError(w, 500, "Не удалось загрузить настройки")
			return
		}
		httpapi.WriteJSON(w, 200, layout)
		return
	}
	var layout []widgetPosition
	if httpapi.DecodeJSON(w, r, &layout) != nil || !validLayout(layout) {
		httpapi.WriteError(w, 400, "Проверьте параметры")
		return
	}
	raw, err := json.Marshal(layout)
	if err == nil {
		_, err = m.db.ExecContext(ctx, `INSERT INTO workspace_dashboards(user_id,layout) VALUES($1,$2)
  ON CONFLICT(user_id) DO UPDATE SET layout=excluded.layout`, actor.ID, raw)
	}
	if err != nil {
		httpapi.WriteError(w, 500, "Не удалось сохранить настройки")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
