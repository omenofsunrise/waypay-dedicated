package workspace

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"
	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

const notifyPermission = "workspace.notify"
const notificationSchema = `CREATE TABLE workspace_notifications (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 module text NOT NULL, sender text NOT NULL, event_key text NOT NULL,
 employees text[] NOT NULL, roles text[] NOT NULL,
 due timestamptz NOT NULL, payload jsonb NOT NULL,
 UNIQUE(module,sender,event_key)
);
CREATE INDEX workspace_notifications_due ON workspace_notifications(module,due DESC,id DESC);
CREATE TABLE workspace_notification_reads (
 user_id text NOT NULL, notification_id bigint NOT NULL REFERENCES workspace_notifications ON DELETE CASCADE,
 PRIMARY KEY(user_id,notification_id)
);`

type noticeAction struct {
	Label   string `json:"label"`
	Href    string `json:"href,omitempty"`
	Command string `json:"command,omitempty"`
}
type notice struct {
	Title   string         `json:"title"`
	Message string         `json:"message,omitempty"`
	Href    string         `json:"href,omitempty"`
	Actions []noticeAction `json:"actions,omitempty"`
}
type delivery struct {
	notice
	Key       string     `json:"key"`
	At        *time.Time `json:"at,omitempty"`
	Employees []string   `json:"employees"`
	Roles     []string   `json:"roles"`
}

var internalLink = regexp.MustCompile(`^#(overview|clients|sales|investors|settings|employees|module)(/[a-zA-Z0-9._-]+)*(\?[a-zA-Z0-9%_=&.+:-]+)?$`)
var commandName = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

func validDelivery(d delivery) bool {
	if strings.TrimSpace(d.Key) == "" || len(d.Key) > 160 || strings.TrimSpace(d.Title) == "" || len(d.Title) > 480 || len(d.Message) > 6000 || len(d.Actions) > 4 || len(d.Employees)+len(d.Roles) > 100 {
		return false
	}
	if d.Href != "" && (len(d.Href) > 512 || !internalLink.MatchString(d.Href)) {
		return false
	}
	for _, a := range d.Actions {
		if strings.TrimSpace(a.Label) == "" || len(a.Label) > 200 || (a.Command == "") == (a.Href == "") || (a.Command != "" && !commandName.MatchString(a.Command)) || (a.Href != "" && (len(a.Href) > 512 || !internalLink.MatchString(a.Href))) {
			return false
		}
	}
	return true
}

func (m *module) notify(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u, _ := ctx.Value(rbac.UserKey).(rbac.User)
	id := r.PathValue("id")
	p, ok := m.plugins[id]
	if u.ID == "" || !ok || p.SHA256 != r.PathValue("sha") || !m.allowed(r, p) {
		httpapi.WriteError(w, 403, "Доступ закрыт")
		return
	}
	var d delivery
	if httpapi.DecodeJSON(w, r, &d) != nil || !validDelivery(d) {
		httpapi.WriteError(w, 400, "Проверьте параметры")
		return
	}
	if len(d.Employees)+len(d.Roles) > 0 {
		if !m.authorize(ctx, sdk.Policy{Rules: []string{notifyPermission}}, sdk.Attributes{}) {
			httpapi.WriteError(w, 403, "Доступ закрыт")
			return
		}
		var valid bool
		err := m.db.QueryRowContext(ctx, `SELECT
   (SELECT count(*) FROM employees WHERE active AND id::text=ANY($1::text[]))=$2 AND
   (SELECT count(*) FROM roles WHERE active AND name=ANY($3::text[]))=$4`, pq.Array(d.Employees), len(d.Employees), pq.Array(d.Roles), len(d.Roles)).Scan(&valid)
		if err != nil {
			noticeError(w)
			return
		}
		if !valid {
			httpapi.WriteError(w, 400, "Проверьте параметры")
			return
		}
	}
	raw, _ := json.Marshal(d.notice)
	var enabled bool
	err := m.db.QueryRowContext(ctx, `WITH available AS (
 SELECT NOT EXISTS(SELECT FROM workspace_plugins WHERE module=$1 AND NOT enabled) AS ok
 ), saved AS (
 INSERT INTO workspace_notifications(module,sender,event_key,employees,roles,due,payload)
 SELECT $1,$2,$3,coalesce($4::text[],'{}'),coalesce($5::text[],'{}'),coalesce($6::timestamptz,now()),$7::jsonb
 FROM available WHERE ok ON CONFLICT DO NOTHING)
 SELECT ok FROM available`, id, u.ID, d.Key, pq.Array(d.Employees), pq.Array(d.Roles), d.At, raw).Scan(&enabled)
	if err != nil {
		noticeError(w)
		return
	}
	if !enabled {
		httpapi.WriteError(w, 403, "Доступ закрыт")
		return
	}
	w.WriteHeader(204)
}

func noticeError(w http.ResponseWriter) {
	httpapi.WriteError(w, 503, "Не удалось обновить уведомления")
}

// Apply the same audience and access rules when reading and marking messages.
const visibleNotices = ` FROM workspace_notifications n
 LEFT JOIN workspace_notification_reads seen ON seen.notification_id=n.id AND seen.user_id=$1
 WHERE n.due<=now() AND n.module=ANY($2::text[])
 AND NOT EXISTS(SELECT FROM workspace_plugins p WHERE p.module=n.module AND NOT p.enabled)
 AND ((cardinality(n.employees)=0 AND cardinality(n.roles)=0 AND n.sender=$1)
 OR $3=ANY(n.employees) OR n.roles && $4::text[])`

func (m *module) inbox(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u, _ := ctx.Value(rbac.UserKey).(rbac.User)
	if u.ID == "" {
		httpapi.WriteError(w, 401, "Доступ закрыт")
		return
	}
	modules := []string{}
	for id, p := range m.plugins {
		if m.allowed(r, p) {
			modules = append(modules, id)
		}
	}
	args := []any{u.ID, pq.Array(modules), u.MembershipID, pq.Array(u.Roles)}
	if r.Method == http.MethodPut {
		var body struct {
			ID  string `json:"id"`
			All bool   `json:"all"`
		}
		if httpapi.DecodeJSON(w, r, &body) != nil || body.All == (body.ID != "") {
			httpapi.WriteError(w, 400, "Проверьте параметры")
			return
		}
		_, err := m.db.ExecContext(ctx, `INSERT INTO workspace_notification_reads(user_id,notification_id)
  SELECT $1,n.id`+visibleNotices+` AND seen.user_id IS NULL AND ($5='' OR n.id::text=$5) ON CONFLICT DO NOTHING`, append(args, body.ID)...)
		if err != nil {
			noticeError(w)
			return
		}
		w.WriteHeader(204)
		return
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 50 {
		limit = 30
	}
	var result json.RawMessage
	err := m.db.QueryRowContext(ctx, `WITH visible AS (
 SELECT n.id,n.module,n.due,seen.user_id IS NULL unread`+visibleNotices+`
 ), page AS (
 SELECT * FROM visible ORDER BY due DESC,id DESC LIMIT $5 OFFSET $6
 )
 SELECT jsonb_build_object('total',count(*),'unread',count(*) FILTER(WHERE unread),
 'items',coalesce((SELECT jsonb_agg(n.payload || jsonb_build_object('id',p.id::text,'module',p.module,
 'at',p.due,'unread',p.unread) ORDER BY p.due DESC,p.id DESC) FROM page p JOIN workspace_notifications n USING(id)),'[]'::jsonb))
 FROM visible`, append(args, limit, max(0, offset))...).Scan(&result)
	if err != nil {
		noticeError(w)
		return
	}
	httpapi.WriteJSON(w, 200, result)
}
