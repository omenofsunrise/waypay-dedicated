package extensions

import (
	"net/http"
	"slices"
	"sync"

	"waypay_dedicated/internal/httpapi"
)

// Preview state exists only for this process and never touches an instance.
func previewStages(mux *http.ServeMux, m Manifest) {
	var mu sync.Mutex
	code := ""
	revision := 0
	mux.HandleFunc("GET /dev/stages", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		values := map[string]any{}
		if code != "" {
			values[m.ID] = map[string]any{"code": code, "revision": revision, "label": m.ContractStages[code].Label, "actor": "dev"}
		}
		httpapi.WriteJSON(w, 200, values)
	})
	mux.HandleFunc("PUT /sales/demo/stage", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Module   string `json:"module"`
			Code     string `json:"code"`
			Revision int    `json:"revision"`
		}
		if httpapi.DecodeJSON(w, r, &body) != nil || body.Module != m.ID {
			httpapi.WriteError(w, 400, "Проверьте параметры статуса")
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if body.Revision != revision {
			httpapi.WriteError(w, 409, "Статус изменился. Обновите страницу")
			return
		}
		if !slices.Contains(m.ContractStages[body.Code].From, code) {
			httpapi.WriteError(w, 422, "Переход в этот статус недоступен")
			return
		}
		code = body.Code
		revision++
		w.WriteHeader(204)
	})
}
