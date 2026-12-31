package workspace

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"sort"

	"waypay_dedicated/internal/extensions"
	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

type module struct {
	db        *sql.DB
	authorize sdk.Authorize
	plugins   map[string]extensions.Package
}
type options struct {
	Enabled  *bool             `json:"enabled"`
	Settings map[string]string `json:"settings"`
	SHA      string            `json:"sha256"`
}

func New(packages []extensions.Package) sdk.Module {
	m := &module{plugins: map[string]extensions.Package{}}
	for _, p := range packages {
		if p.Manifest.UI != nil {
			m.plugins[p.Manifest.ID] = p
		}
	}
	return m
}
func (m *module) Manifest() sdk.Manifest {
	return sdk.Manifest{Name: "workspace", Version: "1.0.0", Permissions: []sdk.Permission{{Key: notifyPermission, Description: "Отправка уведомлений сотрудникам и ролям"}}}
}
func (m *module) Register(c *sdk.Context) error {
	m.db = c.DB
	m.authorize = c.Authorize
	if err := c.Migrations.Register(sdk.Migration{Version: 1, Name: "workspace_plugins", UpSQL: `
 CREATE TABLE workspace_plugins (
 module text PRIMARY KEY,
 enabled boolean NOT NULL,
 settings jsonb NOT NULL,
 updated_by text NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now()
 );`}, sdk.Migration{Version: 2, Name: "extension_records", UpSQL: `
 CREATE TABLE workspace_records(
 module text NOT NULL, entity text NOT NULL,id text NOT NULL,
 revision bigint NOT NULL CHECK(revision>0),state text NOT NULL,
 updated timestamptz NOT NULL, body jsonb NOT NULL,
 PRIMARY KEY(module,entity,id)
 );
 CREATE INDEX workspace_records_list ON workspace_records(module,entity,updated DESC,id);
 `}, sdk.Migration{Version: 3, Name: "automation_runs", UpSQL: `
 CREATE TABLE workspace_automation_runs (
 module text NOT NULL, rule text NOT NULL, trigger_key text NOT NULL,
 started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(module,rule,trigger_key)
 );`}, sdk.Migration{Version: 4, Name: "personal_dashboards", UpSQL: dashboardSchema}, sdk.Migration{Version: 5, Name: "notifications", UpSQL: notificationSchema}); err != nil {
		return err
	}
	for _, route := range []sdk.Route{
		{Method: "GET", Path: "/workspace/notifications", Handler: m.inbox},
		{Method: "PUT", Path: "/workspace/notifications/read", Handler: m.inbox},
		{Method: "POST", Path: "/workspace/plugins/{id}/{sha}/notifications", Handler: m.notify},
		{Method: "GET", Path: "/workspace/dashboard", Handler: m.dashboard},
		{Method: "PUT", Path: "/workspace/dashboard", Handler: m.dashboard},
		{Method: "GET", Path: "/workspace/plugins", Handler: m.list},
		{Method: "GET", Path: "/workspace/plugins/{id}/{sha}", Handler: m.load},
		{Method: "POST", Path: "/workspace/plugins/{id}/{sha}/rpc/{method}", Handler: m.load},
		{Method: "PUT", Path: "/workspace/plugins/{id}", RequiredPerm: rbac.ManageExtensions, Handler: m.save},
	} {
		if err := c.RegisterRoute(route); err != nil {
			return err
		}
	}
	return nil
}
func (m *module) allowed(r *http.Request, p extensions.Package) bool {
	ui := p.Manifest.UI
	attrs := sdk.Attributes{Resource: map[string]string{"module": p.Manifest.ID}, Environment: map[string]string{"method": r.Method}}
	return m.authorize(r.Context(), sdk.Policy{Rules: []string{ui.Permission}}, attrs) && (ui.Policy == nil || m.authorize(r.Context(), *ui.Policy, attrs))
}
func (m *module) fieldAllowed(r *http.Request, p extensions.Package, key string) bool {
	policy, restricted := p.Manifest.UI.Fields[key]
	if !restricted {
		return true
	}
	return m.authorize(r.Context(), policy, sdk.Attributes{Resource: map[string]string{"module": p.Manifest.ID, "field": key}, Environment: map[string]string{"method": r.Method}})
}
func (m *module) list(w http.ResponseWriter, r *http.Request) {
	rows, err := m.db.QueryContext(r.Context(), "SELECT module,enabled,settings FROM workspace_plugins")
	if err != nil {
		httpapi.WriteError(w, 503, "Не удалось загрузить настройки")
		return
	}
	defer rows.Close()
	prefs := map[string]options{}
	for rows.Next() {
		var id string
		var data []byte
		var opt options
		if rows.Scan(&id, &opt.Enabled, &data) != nil || json.Unmarshal(data, &opt.Settings) != nil {
			httpapi.WriteError(w, 500, "Ошибка настроек")
			return
		}
		prefs[id] = opt
	}
	if rows.Err() != nil {
		httpapi.WriteError(w, 503, "Не удалось загрузить настройки")
		return
	}
	ids := []string{}
	for id, p := range m.plugins {
		if m.allowed(r, p) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	items := []map[string]any{}
	for _, id := range ids {
		p, opt := m.plugins[id], prefs[id]
		settings := map[string]string{}
		ui := *p.Manifest.UI
		ui.Settings = map[string]string{}
		ui.Fields = nil
		for k, label := range p.Manifest.UI.Settings {
			if !m.fieldAllowed(r, p, k) {
				continue
			}
			ui.Settings[k] = label
			settings[k] = opt.Settings[k]
		}
		items = append(items, map[string]any{"id": id, "version": p.Manifest.Version, "sha256": p.SHA256, "ui": ui, "hooks": p.Manifest.Hooks, "enabled": opt.Enabled == nil || *opt.Enabled, "settings": settings})
	}
	httpapi.WriteJSON(w, 200, map[string]any{"items": items})
}
func (m *module) load(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, ok := m.plugins[id]
	if !ok || p.SHA256 != r.PathValue("sha") || !m.allowed(r, p) {
		http.NotFound(w, r)
		return
	}
	method := r.PathValue("method")
	if r.Method == http.MethodPost {
		perm, declared := p.Manifest.UI.RPC[method]
		attrs := sdk.Attributes{Resource: map[string]string{"module": id, "method": method}}
		if !declared || !m.authorize(r.Context(), sdk.Policy{Rules: []string{perm}}, attrs) {
			httpapi.WriteError(w, 403, "Нет доступа к методу расширения")
			return
		}
	}
	var enabled bool
	if err := m.db.QueryRowContext(r.Context(), `SELECT coalesce((SELECT enabled FROM workspace_plugins WHERE module=$1),true)`, id).Scan(&enabled); err != nil {
		httpapi.WriteError(w, 503, "Ошибка настроек")
		return
	}
	if !enabled {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodPost {
		var body json.RawMessage
		if httpapi.DecodeJSON(w, r, &body) != nil {
			httpapi.WriteError(w, 400, "Некорректный запрос")
			return
		}
		actor := r.Context().Value(rbac.UserKey).(rbac.User)
		result, err := p.CallRPC(r.Context(), sdk.RPCRequest{Actor: actor.ID, Method: method, Body: body, RequestKey: r.Header.Get("Idempotency-Key")})
		if err != nil {
			httpapi.WriteError(w, 502, "Ошибка вызова расширения")
			return
		}
		httpapi.WriteJSON(w, 200, result)
		return
	}
	httpapi.WriteJSON(w, 200, map[string]string{"js": p.UIAssets["ui/index.js"], "css": p.UIAssets["ui/style.css"]})
}
func (m *module) save(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, ok := m.plugins[id]
	if !ok || !m.allowed(r, p) {
		http.NotFound(w, r)
		return
	}
	var opt options
	if httpapi.DecodeJSON(w, r, &opt) != nil || opt.Enabled == nil || opt.Settings == nil {
		httpapi.WriteError(w, 400, "Проверьте параметры")
		return
	}
	if opt.SHA != p.SHA256 {
		httpapi.WriteError(w, 409, "Версия изменилась. Обновите страницу")
		return
	}
	for k, v := range opt.Settings {
		if !m.fieldAllowed(r, p, k) {
			httpapi.WriteError(w, 403, "Нет доступа к настройке")
			return
		}
		if _, ok := p.Manifest.UI.Settings[k]; !ok || len(v) > 1024 {
			httpapi.WriteError(w, 400, "Проверьте параметры")
			return
		}
	}
	data, _ := json.Marshal(opt.Settings)
	actor := r.Context().Value(rbac.UserKey).(rbac.User)
	_, err := m.db.ExecContext(r.Context(), `INSERT INTO workspace_plugins(module,enabled,settings,updated_by) VALUES($1,$2,$3,$4)
 ON CONFLICT(module) DO UPDATE SET enabled=excluded.enabled,settings=workspace_plugins.settings||excluded.settings,updated_by=excluded.updated_by,updated_at=now()`, id, *opt.Enabled, string(data), actor.ID)
	if err != nil {
		httpapi.WriteError(w, 500, "Не удалось сохранить настройки")
		return
	}
	w.WriteHeader(204)
}
