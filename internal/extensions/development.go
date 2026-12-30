package extensions

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"

	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/sdk"
)

// ReadSource validates the unsigned manifest with the same decoder as Pack.
func ReadSource(root *os.Root) (Manifest, error) {
	var m Manifest
	raw, err := readRoot(root, manifestName, maxManifestSize)
	if err != nil {
		return m, err
	}
	if err = decode(raw, &m); err != nil {
		return m, err
	}
	return m, m.validate()
}

func CheckPackage(archive []byte, key ed25519.PublicKey, policy Policy) (Package, error) {
	pkg, err := verify(archive, key, true)
	if err != nil {
		return Package{}, err
	}
	return pkg, policy.validateAndOrder([]Package{pkg})
}

// Preview mounts only the declared endpoints of one local development package.
// The CLI authenticates the loopback session and supplies a synthetic actor.
func Preview(mux *http.ServeMux, p Package, settings Integration) error {
	m := p.Manifest
	previewStages(mux, m)
	m.previewFlows(mux)
	if err := m.entityRoutes(nil, func(route sdk.Route) error { mux.HandleFunc(route.Method+" "+route.Path, route.Handler); return nil }); err != nil {
		return err
	}
	mux.HandleFunc("GET /dev/manifest", func(w http.ResponseWriter, r *http.Request) { httpapi.WriteJSON(w, 200, m) })
	if m.UI != nil {
		mux.HandleFunc("GET /workspace/plugins", func(w http.ResponseWriter, r *http.Request) {
			httpapi.WriteJSON(w, 200, map[string]any{"items": []any{map[string]any{"id": m.ID, "version": m.Version, "sha256": p.SHA256, "enabled": true, "settings": map[string]string{}, "ui": m.UI}}})
		})
		path := "/workspace/plugins/" + m.ID + "/" + p.SHA256
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			httpapi.WriteJSON(w, 200, map[string]string{"js": p.UIAssets["ui/index.js"], "css": p.UIAssets["ui/style.css"]})
		})
		mux.HandleFunc("POST "+path+"/rpc/{method}", func(w http.ResponseWriter, r *http.Request) {
			var body json.RawMessage
			if httpapi.DecodeJSON(w, r, &body) != nil {
				httpapi.WriteError(w, 400, "Некорректный JSON")
				return
			}
			result, err := p.CallRPC(r.Context(), sdk.RPCRequest{Actor: "dev", Body: body, Method: r.PathValue("method"), RequestKey: r.Header.Get("Idempotency-Key")})
			if err != nil {
				httpapi.WriteError(w, 502, "Ошибка RPC")
				return
			}
			httpapi.WriteJSON(w, 200, result)
		})
	} else {
		mux.HandleFunc("GET /workspace/plugins", func(w http.ResponseWriter, r *http.Request) {
			httpapi.WriteJSON(w, 200, map[string]any{"items": []any{}})
		})
	}
	if len(m.Routes) > 0 {
		cb, err := httpCallback(settings)
		if err != nil {
			return err
		}
		prefix := "/workspace/http/" + m.ID
		for _, route := range m.Routes {
			mux.HandleFunc(route.Method+" "+prefix+route.Path, func(w http.ResponseWriter, r *http.Request) { cb.forward(w, r, prefix, "dev") })
		}
	}
	mod, err := makeExternalModule(m, settings)
	if err != nil {
		return err
	}
	for _, hook := range m.Hooks {
		mux.HandleFunc("POST /dev/hooks/"+hook.Point+"/"+hook.Name, func(w http.ResponseWriter, r *http.Request) {
			var body json.RawMessage
			if httpapi.DecodeJSON(w, r, &body) != nil {
				httpapi.WriteError(w, 400, "Некорректный JSON")
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			defer cancel()
			raw, err := mod.callHook(ctx, hook, body)
			if err != nil || !json.Valid(raw) {
				httpapi.WriteError(w, 502, fmt.Sprintf("Ошибка хука %s", hook.Name))
				return
			}
			httpapi.WriteJSON(w, 200, raw)
		})
	}
	return nil
}
