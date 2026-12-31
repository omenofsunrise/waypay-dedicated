package extensions

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"waypay_dedicated/internal/background"
	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/sdk"
)

type Automation struct {
	Event    string            `json:"event,omitempty"`
	Interval int64             `json:"interval_seconds,omitempty"`
	When     map[string]string `json:"when,omitempty"`
	Steps    []FlowStep        `json:"steps"`
}
type FlowStep struct {
	Create string            `json:"create,omitempty"`
	State  string            `json:"state,omitempty"`
	As     string            `json:"as,omitempty"`
	Emit   string            `json:"emit,omitempty"`
	Values map[string]string `json:"values"`
}

func (m Manifest) validateAutomations(subs, workers map[string]bool) error {
	if len(m.Automations) == 0 {
		return nil
	}
	if _, ok := m.Requires["workspace"]; !ok || len(m.Automations) > 64 {
		return fmt.Errorf("automations require workspace and at most 64 rules")
	}
	graph := map[string][]string{}
	recordEvent := m.ID + ".record.v1"
	for entity := range m.Entities {
		graph[recordEvent+":"+entity] = []string{recordEvent}
	}
	for name, a := range m.Automations {
		id := "flow." + name
		invalid := func() error { return fmt.Errorf("invalid automation %q", name) }
		if !paymentCode.MatchString(name) || subs[id] || workers[id] || len(a.Steps) == 0 || len(a.Steps) > 32 {
			return invalid()
		}
		if a.Event == "" {
			if a.Interval < 10 || a.Interval > 31536000 || len(a.When) != 0 {
				return invalid()
			}
		} else {
			owner, valid := sdk.EventOwner(a.Event)
			_, dep := m.Requires[owner]
			if !valid || (!dep && owner != m.ID) || a.Interval != 0 {
				return invalid()
			}
		}
		for k := range a.When {
			if !paymentCode.MatchString(k) {
				return invalid()
			}
		}
		source := a.Event
		if entity, filtered := a.When["entity"]; source == recordEvent && filtered {
			if _, ok := m.Entities[entity]; !ok {
				return invalid()
			}
			source += ":" + entity
		}
		aliases := map[string]bool{}
		for _, step := range a.Steps {
			if (step.Create == "") == (step.Emit == "") || len(step.Values) > 100 {
				return invalid()
			}
			out := step.Emit
			for k, v := range step.Values {
				if !paymentCode.MatchString(k) || len(v) > 4096 {
					return invalid()
				}
				if strings.HasPrefix(v, "$") && v != "$time" && v != "$run" && !strings.HasPrefix(v, "$$") &&
					!(strings.HasPrefix(v, "$event.") && a.Event != "" && paymentCode.MatchString(v[7:])) &&
					!(strings.HasPrefix(v, "$step.") && aliases[v[6:]]) {
					return invalid()
				}
			}
			if step.Create != "" {
				e, ok := m.Entities[step.Create]
				if !ok || e.Binding != "" || (len(e.States) > 0 && !slices.Contains(e.States[step.State], "")) || (len(e.States) == 0 && step.State != "") {
					return invalid()
				}
				for k := range step.Values {
					if _, ok := e.Fields[k]; !ok {
						return invalid()
					}
				}
				for k, f := range e.Fields {
					if f.Required && strings.TrimSpace(step.Values[k]) == "" {
						return invalid()
					}
				}
				if step.As != "" {
					if !paymentCode.MatchString(step.As) || aliases[step.As] {
						return invalid()
					}
					aliases[step.As] = true
				}
				out = recordEvent + ":" + step.Create
			} else if owner, ok := sdk.EventOwner(out); !ok || owner != m.ID || out == m.ID+".record.v1" || step.As != "" || step.State != "" {
				return invalid()
			}
			if a.Event != "" {
				graph[source] = append(graph[source], out)
			}
		}
	}
	// Dependencies are acyclic. Reject internal feedback loops, including implicit record events.
	seen := map[string]int{}
	var visit func(string) bool
	visit = func(key string) bool {
		if seen[key] != 0 {
			return seen[key] == 2
		}
		seen[key] = 1
		for _, next := range graph[key] {
			if !visit(next) {
				return false
			}
		}
		seen[key] = 2
		return true
	}
	for key := range graph {
		if !visit(key) {
			return fmt.Errorf("automation cycle at %s", key)
		}
	}
	return nil
}

func (m Manifest) registerAutomations(host *sdk.Context) error {
	for name, a := range m.Automations {
		id := "flow." + name
		if a.Event != "" {
			err := host.RegisterSubscription(sdk.Subscription{Name: id, Event: a.Event, Handle: func(ctx context.Context, event sdk.Event) error {
				return m.runFlow(ctx, host, name, a, "event:"+event.ID, event.OccurredAt, event.Payload)
			}})
			if err != nil {
				return err
			}
			continue
		}
		err := host.RegisterWorker(sdk.Worker{Name: id, Singleton: true, Run: func(ctx context.Context) error {
			for ctx.Err() == nil {
				now := time.Now().UTC()
				start := time.Unix(now.Unix()/a.Interval*a.Interval, 0).UTC()
				err := m.runFlow(ctx, host, name, a, "timer:"+strconv.FormatInt(start.Unix(), 10), start, nil)
				if err != nil {
					return err
				}
				if err = background.Wait(ctx, time.Until(start.Add(time.Duration(a.Interval)*time.Second))); err != nil {
					return err
				}
			}
			return ctx.Err()
		}})
		if err != nil {
			return err
		}
	}
	return nil
}

func (a Automation) input(body []byte) (map[string]string, bool, error) {
	data := map[string]string{}
	if a.Event == "" {
		return data, true, nil
	}
	var raw map[string]any
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&raw); err != nil {
		return nil, false, err
	}
	for key, value := range raw {
		switch value.(type) {
		case string, bool, json.Number:
			data[key] = fmt.Sprint(value)
		}
	}
	for key, want := range a.When {
		if value, ok := data[key]; !ok || value != want {
			return data, false, nil
		}
	}
	return data, true, nil
}

func (m Manifest) runFlow(ctx context.Context, host *sdk.Context, name string, a Automation, key string, at time.Time, body []byte) error {
	data, match, err := a.input(body)
	if err != nil || !match {
		return err
	}
	tx, err := host.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "LOCK TABLE workspace_plugins IN SHARE MODE"); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO workspace_automation_runs(module,rule,trigger_key)
 SELECT $1,$2,$3 WHERE NOT EXISTS(SELECT FROM workspace_plugins WHERE module=$1 AND NOT enabled)
 ON CONFLICT DO NOTHING`, m.ID, name, key)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	store := &entityStore{module: m.ID, host: host}
	if _, err = m.steps(ctx, store, tx, name, a, key, at, data); err != nil {
		return err
	}
	return tx.Commit()
}

type flowResult struct {
	Create string            `json:"create,omitempty"`
	Record *record           `json:"record,omitempty"`
	Emit   string            `json:"emit,omitempty"`
	Values map[string]string `json:"values,omitempty"`
}

func (m Manifest) steps(ctx context.Context, store *entityStore, tx *sql.Tx, name string, a Automation, key string, at time.Time, data map[string]string) ([]flowResult, error) {
	result := []flowResult{}
	refs := map[string]string{"$run": key, "$time": at.UTC().Format(time.RFC3339)}
	for k, v := range data {
		refs["$event."+k] = v
	}
	size := 0
	for i, step := range a.Steps {
		values := map[string]string{}
		for k, v := range step.Values {
			if strings.HasPrefix(v, "$$") {
				v = v[1:]
			} else if strings.HasPrefix(v, "$") {
				val, ok := refs[v]
				if !ok {
					return nil, fmt.Errorf("step %d missing %s", i+1, v)
				}
				v = val
			}
			size += len(v)
			if len(v) > 4096 || size > 1<<20 {
				return nil, fmt.Errorf("automation data too large")
			}
			values[k] = v
		}
		if step.Emit != "" {
			if tx != nil {
				if err := store.host.PublishEvent(ctx, tx, step.Emit, values); err != nil {
					return nil, err
				}
			}
			result = append(result, flowResult{Emit: step.Emit, Values: values})
			continue
		}
		rec := record{ID: rand.Text(), Revision: 1, State: step.State, Actor: "automation:" + m.ID + "/" + name, Updated: time.Now().UTC(), Values: values}
		if err := store.validateRecord(ctx, tx, m.Entities[step.Create], "", rec); err != nil {
			return nil, fmt.Errorf("step %d: %w", i+1, err)
		}
		if tx == nil {
			store.preview[step.Create][rec.ID] = rec
		} else if err := store.saveRecord(ctx, tx, step.Create, "", rec); err != nil {
			return nil, err
		}
		if step.As != "" {
			refs["$step."+step.As] = rec.ID
		}
		result = append(result, flowResult{Create: step.Create, Record: &rec})
	}
	return result, nil
}

func (m Manifest) previewFlows(mux *http.ServeMux) {
	for name, a := range m.Automations {
		mux.HandleFunc("POST /dev/automations/"+name, func(w http.ResponseWriter, r *http.Request) {
			var body json.RawMessage
			if httpapi.DecodeJSON(w, r, &body) != nil {
				httpapi.WriteError(w, 400, "Некорректный JSON")
				return
			}
			data, match, err := a.input(body)
			if err != nil {
				httpapi.WriteError(w, 422, "Ожидается объект")
				return
			}
			store := &entityStore{module: m.ID, preview: map[string]map[string]record{}}
			for entity := range m.Entities {
				store.preview[entity] = map[string]record{}
			}
			results := []flowResult{}
			if match {
				results, err = m.steps(r.Context(), store, nil, name, a, "preview", time.Now(), data)
			}
			if err != nil {
				httpapi.WriteError(w, 422, err.Error())
				return
			}
			httpapi.WriteJSON(w, 200, map[string]any{"matched": match, "steps": results})
		})
	}
}
