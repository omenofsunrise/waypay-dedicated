package extensions

import (
	"bytes"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

type HTTPRoute struct {
	Method     string `json:"method"`
	Path       string `json:"path"`
	Permission string `json:"permission"`
}

var routePath = regexp.MustCompile(`^(/[A-Za-z0-9_-]+|/\{[a-z][a-z0-9_]*\})+$`)

func validateRoutes(routes []HTTPRoute, permissions map[string]bool) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("conflicting or invalid HTTP routes: %v", v)
		}
	}()
	mux := http.NewServeMux()
	for _, r := range routes {
		switch r.Method {
		case "GET", "POST", "PUT", "PATCH", "DELETE":
		default:
			return fmt.Errorf("invalid HTTP method %q", r.Method)
		}
		if !permissions[r.Permission] || !routePath.MatchString(r.Path) {
			return fmt.Errorf("invalid HTTP route or permission %q", r.Path)
		}
		mux.HandleFunc(r.Method+" "+r.Path, http.NotFound)
	}
	return nil
}

func (m *externalModule) registerHTTP(host *sdk.Context) error {
	prefix := "/workspace/http/" + m.manifest.ID
	for _, route := range m.manifest.Routes {
		err := host.RegisterRoute(sdk.Route{Method: route.Method, Path: prefix + route.Path, RequiredPerm: route.Permission, Handler: func(w http.ResponseWriter, r *http.Request) {
			var enabled bool
			if err := host.DB.QueryRowContext(r.Context(), "SELECT coalesce((SELECT enabled FROM workspace_plugins WHERE module=$1),true)", m.manifest.ID).Scan(&enabled); err != nil {
				httpapi.WriteError(w, 503, "Ошибка настроек")
				return
			}
			if !enabled {
				http.NotFound(w, r)
				return
			}
			actor := r.Context().Value(rbac.UserKey).(rbac.User)
			m.http.forward(w, r, prefix, actor.ID)
		}})
		if err != nil {
			return err
		}
	}
	return nil
}

func httpCallback(local Integration) (*callback, error) {
	cb, err := newCallback(local.HTTPURL, local.BackgroundTokenFile, 12*time.Second)
	if err != nil {
		return nil, err
	}
	if local.processToken != "" {
		cb.token = local.processToken
	}
	return cb, nil
}

func (c *callback) forward(w http.ResponseWriter, r *http.Request, prefix, actor string) {
	path, ok := strings.CutPrefix(r.URL.Path, prefix)
	if !ok || strings.ContainsAny(path, "\\\x00") || strings.Contains(strings.ToLower(r.URL.EscapedPath()), "%2f") {
		httpapi.WriteError(w, 400, "Некорректный путь")
		return
	}
	for _, part := range strings.Split(path, "/") {
		if part == "." || part == ".." {
			httpapi.WriteError(w, 400, "Некорректный путь")
			return
		}
	}
	target, _ := url.Parse(c.endpoint)
	target.Path = strings.TrimSuffix(target.Path, "/") + path
	target.RawPath = ""
	target.RawQuery = r.URL.RawQuery
	body, err := readLimited(r.Body, 8<<20)
	if err != nil {
		httpapi.WriteError(w, http.StatusRequestEntityTooLarge, "Не удалось прочитать запрос. Максимальный размер 8 МиБ")
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), r.Method, target.String(), bytes.NewReader(body))
	if err != nil {
		httpapi.WriteError(w, 400, "Некорректный запрос")
		return
	}
	for _, key := range []string{"Content-Type", "Accept", "Idempotency-Key", "If-Match"} {
		if value := r.Header.Get(key); value != "" {
			req.Header.Set(key, value)
		}
	}
	req.Header.Set("X-WayPay-Actor", actor)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.client.Do(req)
	if err != nil {
		httpapi.WriteError(w, 502, "Ошибка HTTP расширения")
		return
	}
	defer res.Body.Close()
	data, err := readLimited(res.Body, 16<<20)
	if err != nil || res.StatusCode >= 300 && res.StatusCode < 400 {
		httpapi.WriteError(w, 502, "Некорректный ответ расширения")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	kind, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	switch kind {
	case "application/json", "text/plain":
		w.Header().Set("Content-Type", kind+"; charset=utf-8")
	default:
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", "attachment")
	}
	if d := res.Header.Get("Content-Disposition"); strings.HasPrefix(d, "attachment;") {
		w.Header().Set("Content-Disposition", d)
	}
	if e := res.Header.Get("ETag"); e != "" {
		w.Header().Set("ETag", e)
	}
	status := res.StatusCode
	if status == 401 {
		status = 403
	}
	w.WriteHeader(status)
	if status != 204 && r.Method != "HEAD" {
		_, _ = w.Write(data)
	}
}
