package workspace

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"sort"

	"waypay_dedicated/internal/extensions"
	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

type module struct {
	db      *sql.DB
	plugins map[string]extensions.Package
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
func (m *module) Manifest() sdk.Manifest { return sdk.Manifest{Name: "workspace", Version: "1.0.0"} }
func (m *module) Register(c *sdk.Context) error {
	m.db = c.DB
	if err := c.Migrations.Register(sdk.Migration{Version: 1, Name: "workspace_plugins", UpSQL: `
 CREATE TABLE workspace_plugins (
 module text PRIMARY KEY,
 enabled boolean NOT NULL,
 settings jsonb NOT NULL,
 updated_by text NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now()
 );`}); err != nil {
		return err
	}
	for _, route := range []sdk.Route{
		{Method: "GET", Path: "/workspace/plugins", Handler: m.list},
		{Method: "GET", Path: "/workspace/plugins/{id}/{sha}", Handler: m.load},
		{Method: "PUT", Path: "/workspace/plugins/{id}", RequiredPerm: rbac.ManageExtensions, Handler: m.save},
	} {
		if err := c.RegisterRoute(route); err != nil {
			return err
		}
	}
	return nil
}
func allowed(r *http.Request, p extensions.Package) bool {
	u, _ := r.Context().Value(rbac.UserKey).(rbac.User)
	return !slices.Contains(u.Denied, p.Manifest.UI.Permission) && (slices.Contains(u.Roles, rbac.InstanceAdmin) || slices.Contains(u.Permissions, p.Manifest.UI.Permission))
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
		if allowed(r, p) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	items := []map[string]any{}
	for _, id := range ids {
		p, opt := m.plugins[id], prefs[id]
		settings := map[string]string{}
		for k := range p.Manifest.UI.Settings {
			settings[k] = opt.Settings[k]
		}
		items = append(items, map[string]any{"id": id, "version": p.Manifest.Version, "sha256": p.SHA256, "ui": p.Manifest.UI, "hooks": p.Manifest.Hooks, "enabled": opt.Enabled == nil || *opt.Enabled, "settings": settings})
	}
	httpapi.WriteJSON(w, 200, map[string]any{"items": items})
}
func (m *module) load(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, ok := m.plugins[id]
	if !ok || p.SHA256 != r.PathValue("sha") || !allowed(r, p) {
		http.NotFound(w, r)
		return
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
	httpapi.WriteJSON(w, 200, map[string]string{"js": p.UIAssets["ui/index.js"], "css": p.UIAssets["ui/style.css"]})
}
func (m *module) save(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, ok := m.plugins[id]
	if !ok {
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
