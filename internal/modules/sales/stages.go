package sales

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/lib/pq"
	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

//go:embed defer.sql
var deferSQL string

const stagesSQL = `
CREATE TABLE sales.stage_history(
 contract_id uuid REFERENCES sales.contracts,
 module text NOT NULL,
 revision bigint NOT NULL CHECK(revision>0),
 code text NOT NULL,
 label text NOT NULL,
 actor text NOT NULL,
 changed_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(contract_id,module,revision)
);
CREATE TRIGGER fixed BEFORE UPDATE OR DELETE ON sales.stage_history
 FOR EACH ROW EXECUTE FUNCTION sales.guard();
CREATE VIEW sales.current_stages AS
 SELECT DISTINCT ON (contract_id,module) contract_id,module,revision,code,label,actor,changed_at
 FROM sales.stage_history
 WHERE NOT EXISTS (SELECT FROM workspace_plugins w WHERE w.module=stage_history.module AND NOT w.enabled)
 ORDER BY contract_id,module,revision DESC;
`

var errStageConflict = errors.New("stage changed")
var errStageDenied = errors.New("invalid transition")

func (m *module) stages() map[string]map[string]sdk.ContractStage {
	if m.host.ContractStages == nil {
		return nil
	}
	return m.host.ContractStages()
}

func (m *module) stageModules() pq.StringArray {
	ids := pq.StringArray{}
	for module := range m.stages() {
		ids = append(ids, module)
	}
	return ids
}

func (m *module) stageOptions(w http.ResponseWriter, r *http.Request) {
	stages := m.stages()
	rows, err := m.host.DB.QueryContext(r.Context(), "SELECT module FROM workspace_plugins WHERE NOT enabled")
	if err != nil {
		fail(w, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var module string
		if err = rows.Scan(&module); err != nil {
			fail(w, err)
			return
		}
		delete(stages, module)
	}
	if err = rows.Err(); err != nil {
		fail(w, err)
		return
	}
	type option struct {
		Value string `json:"value"`
		Label string `json:"label"`
	}
	items := []option{}
	for module, steps := range stages {
		for code, step := range steps {
			items = append(items, option{module + ":" + code, step.Label})
		}
	}
	slices.SortFunc(items, func(a, b option) int { return strings.Compare(a.Value, b.Value) })
	httpapi.WriteJSON(w, 200, map[string]any{"items": items})
}

func (m *module) changeStage(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Module   string `json:"module"`
		Code     string `json:"code"`
		Revision *int64 `json:"revision"`
	}
	if httpapi.DecodeJSON(w, r, &request) != nil || request.Revision == nil || *request.Revision < 0 || !uuid(r.PathValue("id")) {
		httpapi.WriteError(w, 400, "Проверьте параметры статуса")
		return
	}
	stage, ok := m.stages()[request.Module][request.Code]
	if !ok {
		httpapi.WriteError(w, 422, "Неизвестный статус договора")
		return
	}
	if stage.Permission != "" && !m.host.Authorize(r.Context(), sdk.Policy{Rules: []string{stage.Permission}}, sdk.Attributes{}) {
		httpapi.WriteError(w, 403, "Недостаточно прав для смены статуса")
		return
	}
	m.changeContract(w, r, func(ctx context.Context, tx *sql.Tx, id string) error {
		if _, err := tx.ExecContext(ctx, "LOCK TABLE workspace_plugins IN SHARE MODE"); err != nil {
			return err
		}
		var enabled bool
		if err := tx.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT FROM workspace_plugins WHERE module=$1 AND NOT enabled)
 AND EXISTS(SELECT FROM sales.summary WHERE id=$2 AND balance>0)`, request.Module, id).Scan(&enabled); err != nil {
			return err
		}
		if !enabled {
			return errStageDenied
		}
		var current string
		var revision int64
		err := tx.QueryRowContext(ctx, "SELECT code,revision FROM sales.current_stages WHERE contract_id=$1 AND module=$2", id, request.Module).Scan(&current, &revision)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if revision != *request.Revision {
			return errStageConflict
		}
		if !slices.Contains(stage.From, current) {
			return errStageDenied
		}
		actor := ctx.Value(rbac.UserKey).(rbac.User).ID
		_, err = tx.ExecContext(ctx, `INSERT INTO sales.stage_history(contract_id,module,revision,code,label,actor) VALUES($1,$2,$3,$4,$5,$6)`, id, request.Module, revision+1, request.Code, stage.Label, actor)
		if err != nil {
			return err
		}
		return m.host.PublishEvent(ctx, tx, "sales.stage.v1", map[string]any{"id": id, "module": request.Module, "from": current, "code": request.Code, "revision": revision + 1, "actor": actor})
	})
}
