package sdk

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"time"
)

func ServeExtension(ctx context.Context, handler http.Handler) error {
	id, version, token := os.Getenv("WAYPAY_MODULE_ID"), os.Getenv("WAYPAY_MODULE_VERSION"), os.Getenv("WAYPAY_TOKEN")
	if id == "" || version == "" || token == "" || handler == nil {
		return errors.New("extension requires a handler and a managed environment")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		cancel()
	}()
	server := &http.Server{
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			if r.Method == http.MethodGet && r.URL.Path == "/readyz" {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]string{"id": id, "version": version})
				return
			}
			handler.ServeHTTP(w, r)
		}),
	}
	stop := make(chan error, 1)
	go func() { stop <- server.Serve(listener) }()
	if _, err := fmt.Println(listener.Addr()); err != nil {
		_ = server.Close()
		return err
	}
	select {
	case err := <-stop:
		return err
	case <-ctx.Done():
		shutdown, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		return server.Shutdown(shutdown)
	}
}
