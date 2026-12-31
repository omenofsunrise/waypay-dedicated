package extensions

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

var investorID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type Entity struct {
	Binding     string                 `json:"binding,omitempty"`
	FixedValues bool                   `json:"fixed_values,omitempty"`
	Read        string                 `json:"read"`
	Write       string                 `json:"write"`
	Fields      map[string]EntityField `json:"fields"`
	States      map[string][]string    `json:"states,omitempty"`
}
type EntityField struct {
	Type     string `json:"type"`
	Required bool   `json:"required,omitempty"`
	Ref      string `json:"ref,omitempty"`
}

func (m Manifest) validateEntities(perms map[string]bool) error {
	if len(m.Entities) == 0 {
		return nil
	}
	if len(m.Entities) > 100 {
		return errors.New("too many entities")
	}
	if _, ok := m.Requires["workspace"]; !ok {
		return errors.New("entities require workspace")
	}
	for name, e := range m.Entities {
		if e.Binding != "" {
			_, sales := m.Requires["sales"]
			field := e.Fields["investor_id"]
			if e.Binding != "sales.investor" || !sales || e.Read != "sales.read" || e.Write != "sales.investors" || field.Type != "text" || !field.Required {
				return fmt.Errorf("invalid investor binding for %s", name)
			}
		}
		if !paymentCode.MatchString(name) || !perms[e.Read] || !perms[e.Write] || len(e.Fields) == 0 || len(e.Fields) > 100 || len(e.States) > 100 {
			return fmt.Errorf("invalid entity %q or permissions", name)
		}
		for k, f := range e.Fields {
			if !paymentCode.MatchString(k) || !slices.Contains([]string{"text", "date", "integer", "positive", "reference"}, f.Type) || (f.Type == "reference") != (f.Ref != "") {
				return fmt.Errorf("invalid field %s.%s", name, k)
			}
			if f.Ref != "" {
				target, ok := m.Entities[f.Ref]
				if !ok || target.Read != e.Read {
					return fmt.Errorf("invalid reference or incompatible read permission %s.%s", name, k)
				}
			}
		}
		reachable := map[string]bool{"": true}
		for state, from := range e.States {
			if !paymentCode.MatchString(state) {
				return fmt.Errorf("invalid state %s", state)
			}
			for _, src := range from {
				if _, ok := e.States[src]; src == state || src != "" && !ok {
					return fmt.Errorf("invalid transition to %s", state)
				}
			}
		}
		for changed := true; changed; {
			changed = false
			for state, from := range e.States {
				for _, src := range from {
					if reachable[src] && !reachable[state] {
						reachable[state] = true
						changed = true
					}
				}
			}
		}
		if len(reachable) != len(e.States)+1 {
			return fmt.Errorf("unreachable state in %s", name)
		}
	}
	return nil
}

type record struct {
	ID       string            `json:"id"`
	Revision int64             `json:"revision"`
	State    string            `json:"state"`
	Values   map[string]string `json:"values"`
	Actor    string            `json:"actor"`
	Updated  time.Time         `json:"updated"`
}
type recordPage struct {
	Items  []record       `json:"items"`
	Counts map[string]int `json:"counts"`
	Total  int            `json:"total"`
}
type entityStore struct {
	host    *sdk.Context
	module  string
	mu      sync.Mutex
	preview map[string]map[string]record
}

func (m Manifest) entityRoutes(host *sdk.Context, register func(sdk.Route) error) error {
	store := &entityStore{host: host, module: m.ID, preview: map[string]map[string]record{}}
	for name, e := range m.Entities {
		store.preview[name] = map[string]record{}
		path := "/workspace/entities/" + m.ID + "/" + name
		for _, spec := range []struct{ method, permission string }{{"GET", e.Read}, {"POST", e.Write}, {"PUT", e.Write}} {
			if err := register(sdk.Route{Method: spec.method, Path: path, RequiredPerm: spec.permission, Handler: func(w http.ResponseWriter, r *http.Request) {
				store.serve(w, r, name, e)
			}}); err != nil {
				return err
			}
		}
	}
	return nil
}
func (s *entityStore) serve(w http.ResponseWriter, r *http.Request, name string, e Entity) {
	if r.Method != "GET" && r.Method != "POST" && r.Method != "PUT" {
		httpapi.WriteError(w, 405, "Метод недоступен")
		return
	}
	ctx := r.Context()
	fail := func() { httpapi.WriteError(w, 500, "Не удалось обработать запись") }
	var tx *sql.Tx
	actor := "dev"
	if s.host == nil {
		s.mu.Lock()
		defer s.mu.Unlock()
	} else {
		actor = ctx.Value(rbac.UserKey).(rbac.User).ID
		if !s.host.Authorize(ctx, sdk.Policy{Rules: []string{e.Read}}, sdk.Attributes{}) {
			httpapi.WriteError(w, 403, "Недостаточно прав")
			return
		}
		var err error
		tx, err = s.host.DB.BeginTx(ctx, nil)
		if err != nil {
			fail()
			return
		}
		defer tx.Rollback()
		if r.Method != "GET" {
			if _, err = tx.ExecContext(ctx, "LOCK TABLE workspace_plugins IN SHARE MODE"); err != nil {
				fail()
				return
			}
		}
		var enabled bool
		if err = tx.QueryRowContext(ctx, "SELECT NOT EXISTS(SELECT FROM workspace_plugins WHERE module=$1 AND NOT enabled)", s.module).Scan(&enabled); err != nil {
			fail()
			return
		}
		if !enabled {
			http.NotFound(w, r)
			return
		}
	}
	if r.Method == "GET" {
		search := strings.TrimSpace(r.URL.Query().Get("search"))
		if !utf8.ValidString(search) || utf8.RuneCountInString(search) > 256 || strings.ContainsRune(search, 0) {
			httpapi.WriteError(w, 400, "Проверьте параметры записи")
			return
		}
		page, err := s.list(r, tx, name, search)
		if err != nil {
			fail()
			return
		}
		httpapi.WriteJSON(w, 200, page)
		return
	}
	var input struct {
		ID       string            `json:"id"`
		Revision int64             `json:"revision"`
		State    string            `json:"state"`
		Values   map[string]string `json:"values"`
	}
	create := r.Method == "POST"
	if httpapi.DecodeJSON(w, r, &input) != nil || (create && (input.ID != "" || input.Revision != 0)) || (!create && (input.ID == "" || input.Revision < 1)) || strings.ContainsRune(input.ID, 0) {
		httpapi.WriteError(w, 400, "Проверьте параметры записи")
		return
	}
	rec := record{ID: input.ID, Revision: input.Revision + 1, Values: input.Values, State: input.State, Actor: actor, Updated: time.Now().UTC()}
	if rec.Values == nil {
		rec.Values = map[string]string{}
	}
	old := ""
	var previous record
	conflict := func() { httpapi.WriteError(w, 409, "Запись изменилась. Обновите список") }
	if e.Binding == "sales.investor" {
		// Serialize edits (including the first insert) with sales' FOR SHARE lock.
		key := rec.Values["investor_id"]
		if !investorID.MatchString(key) || (!create && input.ID != key) {
			httpapi.WriteError(w, 422, "Проверьте инвестора")
			return
		}
		rec.ID = key
		if tx != nil {
			var id string
			err := tx.QueryRowContext(ctx, "SELECT id FROM sales.investors WHERE id=$1 AND investor_kind='person' AND archived_at IS NULL FOR UPDATE", key).Scan(&id)
			if errors.Is(err, sql.ErrNoRows) {
				httpapi.WriteError(w, 422, "Выберите действующего стороннего инвестора")
				return
			}
			if err != nil {
				fail()
				return
			}
		}
		if create {
			_, exists := s.preview[name][key]
			if tx != nil {
				if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM workspace_records WHERE module=$1 AND entity=$2 AND id=$3)", s.module, name, key).Scan(&exists); err != nil {
					fail()
					return
				}
			}
			if exists {
				conflict()
				return
			}
		}
	}
	if create {
		if e.Binding == "" {
			rec.ID = rand.Text()
		}
	} else {
		var rev int64
		if tx == nil {
			previous = s.preview[name][rec.ID]
			rev, old = previous.Revision, previous.State
		} else {
			var raw []byte
			err := tx.QueryRowContext(ctx, "SELECT revision,state,body FROM workspace_records WHERE module=$1 AND entity=$2 AND id=$3 FOR UPDATE", s.module, name, rec.ID).Scan(&rev, &old, &raw)
			if err == nil {
				err = json.Unmarshal(raw, &previous)
			}
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				fail()
				return
			}
		}
		if rev == 0 {
			http.NotFound(w, r)
			return
		}
		if rev != input.Revision {
			conflict()
			return
		}
	}
	if err := s.validateRecord(ctx, tx, e, old, rec); err != nil {
		if errors.Unwrap(err) != nil {
			fail()
		} else {
			httpapi.WriteError(w, 422, err.Error())
		}
		return
	}
	if !create && e.FixedValues && (rec.State == old || !maps.Equal(rec.Values, previous.Values)) {
		httpapi.WriteError(w, 422, "Поля записи зафиксированы")
		return
	}
	if tx == nil {
		s.preview[name][rec.ID] = rec
	} else {
		err := s.saveRecord(ctx, tx, name, old, rec)
		if err != nil || tx.Commit() != nil {
			fail()
			return
		}
	}
	status := 200
	if create {
		status = 201
	}
	httpapi.WriteJSON(w, status, rec)
}
func (v record) matches(term string) bool {
	if term == "" || strings.Contains(strings.ToLower(v.ID), term) || strings.Contains(strings.ToLower(v.State), term) {
		return true
	}
	for _, value := range v.Values {
		if strings.Contains(strings.ToLower(value), term) {
			return true
		}
	}
	return false
}

func (s *entityStore) list(r *http.Request, tx *sql.Tx, name, search string) (recordPage, error) {
	p := httpapi.ParsePage(r, 30, 100)
	q := r.URL.Query()
	state, id := q.Get("state"), q.Get("id")
	out := recordPage{Items: []record{}, Counts: map[string]int{}}
	if tx == nil {
		term := strings.ToLower(search)
		for _, v := range s.preview[name] {
			if (id != "" && id != v.ID) || !v.matches(term) {
				continue
			}
			out.Counts[v.State]++
			if state == "" || state == v.State {
				out.Items = append(out.Items, v)
			}
		}
		slices.SortFunc(out.Items, func(a, b record) int {
			if d := b.Updated.Compare(a.Updated); d != 0 {
				return d
			}
			return strings.Compare(a.ID, b.ID)
		})
		out.Total = len(out.Items)
		start := min(p.Offset, out.Total)
		out.Items = out.Items[start:min(start+p.Limit, out.Total)]
		return out, nil
	}
	var raw []byte
	err := tx.QueryRowContext(r.Context(), `WITH matches AS (
 SELECT state,id,updated,body FROM workspace_records WHERE module=$1 AND entity=$2 AND ($3='' OR id=$3)
 AND ($7::text='' OR strpos(lower(id),lower($7))>0 OR strpos(lower(state),lower($7))>0
      OR EXISTS(SELECT FROM jsonb_each_text(body->'values') AS field WHERE strpos(lower(field.value),lower($7))>0))
 ), filtered AS (SELECT * FROM matches WHERE $4='' OR state=$4)
 SELECT json_build_object('total',(SELECT count(*) FROM filtered),
 'counts',coalesce((SELECT json_object_agg(state,n) FROM (SELECT state,count(*) n FROM matches GROUP BY state)c),'{}'),
 'items',coalesce((SELECT json_agg(body ORDER BY updated DESC,id) FROM (SELECT * FROM filtered ORDER BY updated DESC,id LIMIT $5 OFFSET $6)t),'[]'))`, s.module, name, id, state, p.Limit, p.Offset, search).Scan(&raw)
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(raw, &out)
	return out, err
}

func (s *entityStore) validateRecord(ctx context.Context, tx *sql.Tx, e Entity, old string, rec record) error {
	if _, exists := e.States[rec.State]; (len(e.States) > 0 && !exists) || (rec.State != old && !slices.Contains(e.States[rec.State], old)) {
		return errors.New("Недоступный переход")
	}
	for k := range rec.Values {
		if _, ok := e.Fields[k]; !ok {
			return errors.New("Неизвестное поле")
		}
	}
	for k, f := range e.Fields {
		v := strings.TrimSpace(rec.Values[k])
		if v == "" && !f.Required {
			delete(rec.Values, k)
			continue
		}
		valid := v != "" && len(v) <= 4096 && !strings.ContainsRune(v, 0)
		if valid {
			switch f.Type {
			case "integer", "positive":
				n, err := strconv.ParseInt(v, 10, 54)
				valid = err == nil && (f.Type != "positive" || n > 0)
				v = strconv.FormatInt(n, 10)
			case "date":
				_, err := time.Parse(time.DateOnly, v)
				valid = err == nil
			case "reference":
				if tx == nil {
					_, valid = s.preview[f.Ref][v]
				} else if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM workspace_records WHERE module=$1 AND entity=$2 AND id=$3)", s.module, f.Ref, v).Scan(&valid); err != nil {
					return fmt.Errorf("reference lookup: %w", err)
				}
			}
		}
		if !valid {
			return errors.New("Проверьте поле " + k)
		}
		rec.Values[k] = v
	}
	return nil
}
func (s *entityStore) saveRecord(ctx context.Context, tx *sql.Tx, name, old string, rec record) error {
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO workspace_records(module,entity,id,revision,state,updated,body) VALUES($1,$2,$3,$4,$5,$6,$7)
 ON CONFLICT(module,entity,id) DO UPDATE SET revision=excluded.revision,state=excluded.state,updated=excluded.updated,body=excluded.body`, s.module, name, rec.ID, rec.Revision, rec.State, rec.Updated, string(data))
	if err == nil {
		err = s.host.PublishEvent(ctx, tx, s.module+".record.v1", map[string]any{"entity": name, "id": rec.ID, "revision": rec.Revision, "state": rec.State, "actor": rec.Actor, "from": old})
	}
	return err
}
