// Package comments provides separate, append-only client and contract threads.
package comments

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

var validID = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$").MatchString

func Clients(c *sdk.Context) error {
	return register(c, 4, "people", "clients", "/clients/{id}/comments")
}
func Contracts(c *sdk.Context) error {
	return register(c, 16, "sales", "contracts", "/sales/{id}/comments")
}

// Identifiers are module constants. All request values use SQL parameters.
func register(c *sdk.Context, version int, module, subject, path string) error {
	table := module + ".comments"
	parent := module + "." + subject
	if err := c.Migrations.Register(sdk.Migration{Version: version, Name: "comments", UpSQL: `
 CREATE TABLE ` + table + ` (
   id uuid PRIMARY KEY,
   subject_id uuid NOT NULL REFERENCES ` + parent + `(id),
   author text NOT NULL,
   author_name text NOT NULL,
   body text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 2000),
   created_at timestamptz NOT NULL DEFAULT clock_timestamp()
 );
 CREATE INDEX comments_thread ON ` + table + `(subject_id,created_at DESC,id DESC);`}); err != nil {
		return err
	}
	for _, method := range []string{"GET", "POST"} {
		rules := []string{module + ".read"}
		if method == "POST" {
			rules = append(rules, module+".comment")
		}
		err := c.RegisterRoute(sdk.Route{Method: method, Path: path, Policy: &sdk.Policy{Rules: rules}, Handler: func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "private, no-store")
			id := r.PathValue("id")
			if !validID(id) {
				httpapi.WriteError(w, 400, "Некорректный идентификатор")
				return
			}
			ctx := r.Context()
			user := ctx.Value(rbac.UserKey).(rbac.User)
			if method == "GET" {
				page := httpapi.ParsePage(r, 30, 100)
				var raw json.RawMessage
				err := c.DB.QueryRowContext(ctx, `SELECT json_build_object(
      'total',(SELECT count(*) FROM `+table+` WHERE subject_id=p.id),
      'items',coalesce((SELECT json_agg(x ORDER BY created_at DESC,id DESC) FROM (
       SELECT id,body,created_at,author_name,author=$2 AS mine FROM `+table+`
       WHERE subject_id=p.id ORDER BY created_at DESC,id DESC LIMIT $3 OFFSET $4
      ) x),'[]')) FROM `+parent+` p WHERE p.id=$1`, id, user.ID, page.Limit, page.Offset).Scan(&raw)
				if errors.Is(err, sql.ErrNoRows) {
					httpapi.WriteError(w, 404, "Карточка не найдена")
					return
				}
				if err != nil {
					httpapi.WriteError(w, 500, "Не удалось загрузить комментарии")
					return
				}
				httpapi.WriteJSON(w, 200, raw)
				return
			}
			var input struct {
				Body string `json:"body"`
			}
			key := r.Header.Get("Idempotency-Key")
			if !validID(key) || httpapi.DecodeJSON(w, r, &input) != nil {
				httpapi.WriteError(w, 400, "Некорректный запрос")
				return
			}
			body := strings.TrimSpace(input.Body)
			if body == "" || strings.ContainsRune(body, 0) || utf8.RuneCountInString(body) > 2000 {
				httpapi.WriteError(w, 422, "Введите комментарий до 2000 символов")
				return
			}
			name := "Сотрудник"
			if user.Owner {
				name = "Владелец"
			}
			result, err := c.DB.ExecContext(ctx, `INSERT INTO `+table+`(id,subject_id,author,body,author_name)
    SELECT $1,id,$3,$4,coalesce((SELECT full_name FROM public.employees WHERE id::text=$5),$6)
    FROM `+parent+` WHERE id=$2 ON CONFLICT(id) DO NOTHING`, key, id, user.ID, body, user.MembershipID, name)
			if err != nil {
				httpapi.WriteError(w, 500, "Не удалось сохранить комментарий")
				return
			}
			if n, _ := result.RowsAffected(); n == 0 {
				var same bool
				err = c.DB.QueryRowContext(ctx, `SELECT subject_id=$2 AND author=$3 AND body=$4 FROM `+table+` WHERE id=$1`, key, id, user.ID, body).Scan(&same)
				if errors.Is(err, sql.ErrNoRows) {
					httpapi.WriteError(w, 404, "Карточка не найдена")
					return
				}
				if err != nil || !same {
					httpapi.WriteError(w, 409, "Не удалось подтвердить повторную отправку")
					return
				}
			}
			w.WriteHeader(http.StatusNoContent)
		}})
		if err != nil {
			return err
		}
	}
	return nil
}
