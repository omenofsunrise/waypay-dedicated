package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"time"

	"waypay_dedicated/internal/extensions"
)

func preview(core, tmp string, packages []extensions.Package, port int, once bool) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	startup, stop := context.WithTimeout(ctx, 30*time.Second)
	defer stop()
	runtime, settings, err := extensions.RuntimePolicy(startup, packages, nil, true)
	if err != nil {
		return err
	}
	defer runtime.Close()
	runtime.Watch(ctx, cancel)
	if err = runtime.Ready(startup); err != nil {
		return err
	}
	if _, _, _, err = extensions.PrepareIntegrations(packages, settings); err != nil {
		return err
	}
	mux := http.NewServeMux()
	p := packages[0]
	if err = extensions.Preview(mux, p, settings[p.Manifest.ID]); err != nil {
		return err
	}
	fmt.Println("Process ready")
	if once {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dist := filepath.Join(filepath.Dir(exe), "preview")
	if _, err = os.Stat(filepath.Join(dist, "index.html")); os.IsNotExist(err) {
		dist = filepath.Join(tmp, "preview")
		if err = execute(filepath.Join(core, "web"), "node", "tools/preview.mjs", dist); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	mux.Handle("GET /", http.FileServer(http.Dir(dist)))
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return err
	}
	defer listener.Close()
	host := listener.Addr().String()
	origin := "http://" + host
	var secret [32]byte
	if _, err = rand.Read(secret[:]); err != nil {
		return err
	}
	token := hex.EncodeToString(secret[:])
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.Host != host || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != origin) {
			http.Error(w, "local only", 403)
			return
		}
		if r.URL.Path == "/open/"+token {
			http.SetCookie(w, &http.Cookie{Name: "preview-" + fmt.Sprint(listener.Addr().(*net.TCPAddr).Port), Value: token, HttpOnly: true, SameSite: http.SameSiteStrictMode, Path: "/"})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		cookie, _ := r.Cookie("preview-" + fmt.Sprint(listener.Addr().(*net.TCPAddr).Port))
		if (cookie == nil || cookie.Value != token) && r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "open the preview link", 403)
			return
		}
		mux.ServeHTTP(w, r)
	})
	server := http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	go func() { <-ctx.Done(); server.Close() }()
	fmt.Printf("Preview %s/open/%s\n", origin, token)
	for _, r := range p.Manifest.Routes {
		fmt.Printf("%s /workspace/http/%s%s\n", r.Method, p.Manifest.ID, r.Path)
	}
	for _, h := range p.Manifest.Hooks {
		fmt.Printf("POST /dev/hooks/%s/%s\n", h.Point, h.Name)
	}
	if err = server.Serve(listener); err != http.ErrServerClosed {
		return err
	}
	return nil
}

// kit distributes a native CLI and compiled preview assets without the core source tree.
func kit(core, out string) error {
	dir, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	if err = os.Mkdir(dir, 0755); err != nil {
		return err
	}
	if err = execute(filepath.Join(core, "web"), "node", "tools/preview.mjs", filepath.Join(dir, "preview")); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	bin, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	name := "extension"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err = os.WriteFile(filepath.Join(dir, name), bin, 0755); err != nil {
		return err
	}
	guide, err := os.ReadFile(filepath.Join(core, "docs", "EXTENSIONS.md"))
	if err != nil {
		return err
	}
	for _, id := range []string{"reference", "till", "review", "holiday", "finance", "warehouse", "dispatch"} {
		dst := filepath.Join(dir, "examples", id)
		if err = writeSDK(id, dst); err != nil {
			return err
		}
		files := []string{"main.go", "manifest.json", "ui/index.js"}
		if id == "till" || id == "holiday" || id == "finance" {
			files = append(files, "migrations/001_"+id+".sql")
		}
		for _, file := range files {
			data, err := os.ReadFile(filepath.Join(core, "examples", id, file))
			if err != nil {
				return err
			}
			path := filepath.Join(dst, file)
			if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				return err
			}
			if err = create(path, data); err != nil {
				return err
			}
		}
	}
	guide = bytes.ReplaceAll(guide, []byte("../examples/"), []byte("examples/"))
	return create(filepath.Join(dir, "README.md"), guide)
}
