package sales

import (
	"net/http"
	"strings"

	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/internal/rbac"
)

func (m *module) overview(w http.ResponseWriter, r *http.Request) {
	actor := r.Context().Value(rbac.UserKey).(rbac.User).ID
	m.query(w, r, `SELECT json_build_object(
 'balance',coalesce(sum(balance),0),'overdue',coalesce(sum(overdue),0),
 'latest',(SELECT row_to_json(t) FROM (
 SELECT id,number,customer,total,goods,created_at,terminated_at FROM sales.registry
 WHERE author=$1 AND created_at>=now()-interval '72 hours'
 ORDER BY created_at DESC,number DESC LIMIT 1)t))
 FROM sales.summary WHERE balance>0`, actor)
}

func (m *module) overviewCash(w http.ResponseWriter, r *http.Request) {
	m.query(w, r, `WITH clock AS (SELECT (now() AT TIME ZONE 'Europe/Moscow')::date AS today)
 SELECT json_build_object(
 'available',(SELECT greatest(max(b.balance),0) FROM sales.cash_balances b
 JOIN sales.investor_names i ON i.account_id=b.id WHERE i.archived_at IS NULL AND b.archived_at IS NULL),
 'income',coalesce(sum(o.amount) FILTER(WHERE t.flow='in'),0),
 'expense',coalesce(sum(o.amount) FILTER(WHERE t.flow='out'),0))
 FROM sales.cash_operations o JOIN sales.operation_types t ON t.code=o.kind CROSS JOIN clock
 WHERE o.occurred_on BETWEEN date_trunc('month',today::timestamp)::date AND today
 AND o.kind<>'opening_balance' AND o.reversal_of IS NULL
 AND NOT EXISTS(SELECT FROM sales.cash_operations rev WHERE rev.reversal_of=o.id)`)
}

func (m *module) dueToday(w http.ResponseWriter, r *http.Request) {
	p := httpapi.ParsePage(r, 30, 100)
	m.query(w, r, `WITH due AS (
 SELECT c.id,c.number,c.customer,sum(s.amount-s.covered) amount
 FROM sales.effective_schedule s JOIN sales.contracts c ON c.id=s.contract_id
 WHERE s.due=(now() AT TIME ZONE 'Europe/Moscow')::date AND s.amount>s.covered
 AND NOT EXISTS(SELECT FROM sales.terminations t WHERE t.contract_id=c.id)
 GROUP BY c.id)
 SELECT json_build_object('total',count(*),'amount',coalesce(sum(amount),0),
 'items',coalesce((SELECT json_agg(t ORDER BY number) FROM (SELECT * FROM due ORDER BY number LIMIT $1 OFFSET $2)t),'[]')) FROM due`, p.Limit, p.Offset)
}

func (m *module) paymentSearch(w http.ResponseWriter, r *http.Request) {
	p := httpapi.ParsePage(r, 30, 100)
	q := strings.TrimSpace(r.URL.Query().Get("search"))
	if strings.Trim(q, "0123456789 ,.₽\u00a0\u202f") == "" {
		q = strings.NewReplacer(" ", "", "₽", "", ",", ".", "\u00a0", "", "\u202f", "").Replace(q)
	}
	m.query(w, r, `WITH matches AS (
 SELECT p.request_key id,c.id contract_id,c.number,c.customer,p.amount,p.paid_on,p.recorded_at,p.is_initial,
 EXISTS(SELECT FROM sales.cash_operations rev WHERE rev.reversal_of=p.request_key) reversed,
 EXISTS(SELECT FROM sales.terminations t WHERE t.contract_id=c.id) terminated
 FROM sales.payments p JOIN sales.contracts c ON c.id=p.contract_id
 WHERE $1<>'' AND strpos(lower(concat_ws(' ',c.customer,'№'||c.number,p.amount/100.0,p.paid_on,to_char(p.paid_on,'DD.MM.YYYY'),p.note,p.method_label,
 CASE WHEN p.is_initial THEN 'Первоначальный взнос' ELSE 'Платёж' END)),lower($1))>0)
 SELECT json_build_object('total',(SELECT count(*) FROM matches),'items',coalesce(json_agg(t ORDER BY paid_on DESC,recorded_at DESC,id),'[]'))
 FROM (SELECT * FROM matches ORDER BY paid_on DESC,recorded_at DESC,id LIMIT $2 OFFSET $3)t`, q, p.Limit, p.Offset)
}
