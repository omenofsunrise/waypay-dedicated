package store

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"waypay_dedicated/internal/auth"
	"waypay_dedicated/internal/extensions"
	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/internal/rbac"
)

func (s *Supervisor) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /extensions", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
		io.WriteString(w, page)
	})
	api := http.NewServeMux()
	api.HandleFunc("GET /extensions/api/catalog", s.catalog)
	api.HandleFunc("POST /extensions/api/operations", s.create)
	api.HandleFunc("GET /extensions/api/operations/{id}", s.status)
	engine := rbac.NewEngine()
	mux.HandleFunc("/extensions/api/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		fields := strings.Fields(r.Header.Get("Authorization"))
		if len(r.Header.Values("Authorization")) != 1 || len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
			httpapi.WriteError(w, 401, "Нужен токен администратора")
			return
		}
		user, err := s.Auth.Verify(r.Context(), fields[1])
		if errors.Is(err, auth.ErrDenied) {
			httpapi.WriteError(w, 403, "Доступ закрыт")
			return
		}
		if errors.Is(err, auth.ErrUnavailable) {
			httpapi.WriteError(w, 503, "Не удалось проверить права")
			return
		}
		if err != nil {
			httpapi.WriteError(w, 401, "Проверьте токен и срок его действия")
			return
		}
		if !engine.Can(user, rbac.ManageExtensions) {
			httpapi.WriteError(w, 403, "Нужна роль администратора инстанса")
			return
		}
		api.ServeHTTP(w, r)
	})
	mux.HandleFunc("/_waypay/", http.NotFound)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		proxy := s.proxy.Load()
		if proxy == nil {
			w.Header().Set("Retry-After", "2")
			httpapi.WriteError(w, 503, "Сервер перезапускается")
			return
		}
		proxy.ServeHTTP(w, r)
	})
	return mux
}

func (s *Supervisor) catalog(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	active := s.active.Load()
	previous, err := s.history(ctx, *active)
	if err != nil {
		httpapi.WriteError(w, 500, "Не удалось получить историю версий")
		return
	}
	var current *operation
	op, err := s.current(ctx)
	if err == nil {
		current = &op
	} else if !errors.Is(err, sql.ErrNoRows) {
		httpapi.WriteError(w, 500, "Не удалось проверить операции")
		return
	}
	releases, err := s.Catalog.List(ctx)
	warning := ""
	if err != nil {
		warning = "Каталог недоступен. Можно управлять установленными расширениями."
	}
	if s.proxy.Load() == nil && current == nil {
		warning = "Сервер недоступен. Проверьте журнал запуска или отключите неисправное расширение."
	}
	marketURL, updatesURL := "", ""
	if s.Catalog.URL == "platform" {
		updatesURL = s.Catalog.PlatformURL + "/updates?instance=" + s.Instance
		marketURL = s.Catalog.PlatformURL + "/store?instance=" + s.Instance
	}
	httpapi.WriteJSON(w, 200, map[string]any{"market_url": marketURL, "updates_url": updatesURL, "older": olderReleases(active.Extensions, releases), "installed": active.Extensions, "releases": releases, "previous": previous, "current": current, "warning": warning})
}

func (s *Supervisor) create(w http.ResponseWriter, r *http.Request) {
	var change extensions.Change
	if err := httpapi.DecodeJSON(w, r, &change); err != nil || change.Validate() != nil {
		httpapi.WriteError(w, 400, "Проверьте действие, модуль и версию")
		return
	}
	op, err := s.enqueue(r.Context(), change)
	if errors.Is(err, errBusy) {
		httpapi.WriteError(w, 409, "Дождитесь завершения текущей операции")
		return
	}
	if err != nil {
		httpapi.WriteError(w, 500, "Не удалось сохранить операцию")
		return
	}
	w.Header().Set("Location", "/extensions/api/operations/"+op.ID)
	httpapi.WriteJSON(w, http.StatusAccepted, op)
}

func (s *Supervisor) status(w http.ResponseWriter, r *http.Request) {
	op, err := scanOperation(s.DB.QueryRowContext(r.Context(), `SELECT `+operationFields+` FROM extension_operations
		WHERE instance=$1 AND id::text=$2`, s.Instance, r.PathValue("id")))
	if errors.Is(err, sql.ErrNoRows) {
		httpapi.WriteError(w, 404, "Операция не найдена")
		return
	}
	if err != nil {
		httpapi.WriteError(w, 500, "Не удалось прочитать операцию")
		return
	}
	httpapi.WriteJSON(w, 200, op)
}

func olderReleases(installed []extensions.LockedExtension, releases []extensions.Release) map[string][]string {
	versions := make(map[string]string)
	for _, v := range installed {
		versions[v.ID] = v.Version
	}
	result := make(map[string][]string)
	for _, v := range releases {
		if version, ok := versions[v.ID]; ok && semver.Compare("v"+v.Version, "v"+version) < 0 {
			result[v.ID] = append(result[v.ID], v.Version)
		}
	}
	return result
}
