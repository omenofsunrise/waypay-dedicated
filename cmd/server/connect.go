package main

import (
	"bytes"
	"errors"
	"html"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"waypay_dedicated/internal/auth"
)

func uiDir() string {
	if dir := os.Getenv("DEDICATED_FRONTEND_DIR"); dir != "" {
		return dir
	}
	return "web/dist"
}
func (app application) connect(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self' blob:; style-src 'self'; connect-src 'self'; img-src 'self' data:; font-src 'self'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	token, userID, channel := "", "", ""
	if r.URL.Path == "/connect" {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			http.Error(w, "Войдите через WayPay Platform", 405)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16384)
		if r.URL.RawQuery != "" || r.ParseForm() != nil || len(r.PostForm["access_token"]) != 1 {
			http.Error(w, "Некорректный запрос", 400)
			return
		}
		token = r.PostForm.Get("access_token")
		channel = r.PostForm.Get("channel")
		if len(channel) > 80 || len(r.PostForm["channel"]) > 1 {
			http.Error(w, "Некорректный канал", 400)
			return
		}
		user, err := app.auth.Verify(r.Context(), token)
		if errors.Is(err, auth.ErrUnavailable) {
			http.Error(w, "Сервис временно недоступен", 503)
			return
		}
		if err != nil || !user.Local {
			http.Error(w, "Проверьте вход через Platform и доступ к профилю сотрудника", 403)
			return
		}
		userID = user.ID
	} else if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(405)
		return
	}
	page, err := os.ReadFile(filepath.Join(uiDir(), "index.html"))
	marker := []byte(`<meta name="waypay">`)
	if err != nil || bytes.Count(page, marker) != 1 {
		http.Error(w, "Не найдена сборка waypay-dedicated-frontend", 503)
		return
	}
	meta := `<meta name="waypay" data-channel="` + html.EscapeString(channel) + `" data-instance="` + html.EscapeString(app.cfg.AuthAudience) + `" data-user="` + html.EscapeString(userID) + `" data-platform="` + html.EscapeString(app.cfg.PlatformURL) + `" data-version="` + html.EscapeString(version) + `" content="` + html.EscapeString(token) + `">`
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(bytes.Replace(page, marker, []byte(meta), 1))
}
func uiAsset(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("asset")
	if !filepath.IsLocal(name) || strings.HasPrefix(name, ".") || strings.ContainsAny(name, "/\\") {
		http.NotFound(w, r)
		return
	}
	ext := filepath.Ext(name)
	types := map[string]string{".js": "text/javascript", ".css": "text/css", ".woff2": "font/woff2", ".svg": "image/svg+xml"}
	kind := types[ext]
	if kind == "" {
		http.NotFound(w, r)
		return
	}
	f, err := os.OpenInRoot(filepath.Join(uiDir(), "assets"), name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mime.FormatMediaType(kind, nil))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public,max-age=31536000,immutable")
	http.ServeContent(w, r, name, info.ModTime(), f)
}

var bundleLink = regexp.MustCompile(`(?:src|href)="/assets/([a-zA-Z0-9._-]+)"`)

func checkUI() error {
	if os.Getenv("DEDICATED_FRONTEND_DIR") == "" {
		return nil
	}
	page, err := os.ReadFile(filepath.Join(uiDir(), "index.html"))
	if err != nil {
		return err
	}
	if bytes.Count(page, []byte(`<meta name="waypay">`)) != 1 {
		return errors.New("invalid Dedicated UI entry point")
	}
	script, style := false, false
	for _, match := range bundleLink.FindAllSubmatch(page, -1) {
		name := string(match[1])
		f, err := os.OpenInRoot(filepath.Join(uiDir(), "assets"), name)
		if err != nil {
			return err
		}
		info, err := f.Stat()
		f.Close()
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return errors.New("invalid UI asset " + name)
		}
		script = script || strings.HasSuffix(name, ".js")
		style = style || strings.HasSuffix(name, ".css")
	}
	if !script || !style {
		return errors.New("missing Dedicated UI bundle")
	}
	return nil
}
