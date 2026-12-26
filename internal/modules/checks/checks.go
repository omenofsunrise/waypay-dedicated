// Package checks runs extension validation before opening a write transaction.
package checks

import (
	"context"
	"encoding/json"
	"github.com/lib/pq"
	"net/http"
	"strings"
	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/sdk"
)

func Allow(ctx context.Context, w http.ResponseWriter, host *sdk.Context, point, target, key string, input any) bool {
	if host == nil || (host.HasHooks != nil && !host.HasHooks(point)) {
		return true
	}
	var disabled []string
	if err := host.DB.QueryRowContext(ctx, "SELECT ARRAY(SELECT module FROM workspace_plugins WHERE NOT enabled)").Scan(pq.Array(&disabled)); err != nil {
		httpapi.WriteError(w, 503, "Не удалось загрузить настройки расширений")
		return false
	}
	body, err := json.Marshal(map[string]any{"target": target, "input": input, "errors": []string{}})
	if err != nil {
		httpapi.WriteError(w, 500, "Ошибка подготовки проверки")
		return false
	}
	result, err := host.Execute(ctx, point, sdk.Operation{Body: body, Target: target, RequestKey: key, Disabled: disabled}, func(data json.RawMessage) (json.RawMessage, error) { return data, nil })
	if err != nil {
		httpapi.WriteError(w, 422, "Расширение не смогло проверить операцию")
		return false
	}
	return validate(w, result)
}

func validate(w http.ResponseWriter, result json.RawMessage) bool {
	var decision struct {
		Errors []string `json:"errors"`
	}
	if json.Unmarshal(result, &decision) != nil || decision.Errors == nil {
		httpapi.WriteError(w, 422, "Некорректный результат проверки расширения")
		return false
	}
	if len(decision.Errors) > 0 {
		httpapi.WriteError(w, 422, strings.Join(decision.Errors, " "))
		return false
	}
	return true
}
