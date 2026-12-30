package sales

import (
	"net/http"
	"strings"

	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/sdk"
)

// Each source returns its own stable ID, sort date, title and a small display payload.
// Only constant SQL is assembled. Search text and pagination are bound parameters.
var searchSources = []struct {
	kind  string
	rules []string
	sql   string
}{
	{"clients", []string{"people.read"}, `
 SELECT p.id,p.updated_at,p.full_name,jsonb_build_object('client',p.client,'contacts',p.contacts,'birth_date',p.birth_date)
 FROM people.cards p WHERE p.client_id IS NOT NULL AND NOT p.archived AND p.client<>'archived'
 AND (strpos(lower(p.full_name),q.term)>0 OR EXISTS(SELECT FROM people.contacts a WHERE a.person_id=p.id
 AND (strpos(lower(a.value),q.term)>0 OR (a.kind='phone' AND strpos(a.value,q.phone)>0))))`},
	{"contracts", []string{"sales.read"}, `
 SELECT c.id,c.created_at,c.customer,jsonb_build_object('number',c.number,'text',c.goods,'amount',c.total,'terminated',c.terminated_at IS NOT NULL)
 FROM sales.registry c WHERE strpos(lower(concat_ws(' ',c.customer,'№'||c.number,c.goods)),q.term)>0`},
	{"guarantors", []string{"people.read"}, `
 SELECT p.id,p.updated_at,p.full_name,jsonb_build_object('client',p.client,'contacts',p.contacts,'birth_date',p.birth_date)
 FROM people.cards p WHERE NOT p.archived AND ('guarantor'=ANY(p.roles) OR EXISTS(SELECT FROM sales.guarantors g WHERE g.person_id=p.id))
 AND (strpos(lower(p.full_name),q.term)>0 OR EXISTS(SELECT FROM people.contacts a WHERE a.person_id=p.id
 AND (strpos(lower(a.value),q.term)>0 OR (a.kind='phone' AND strpos(a.value,q.phone)>0))))`},
	{"documents", []string{"people.read", "documents.read"}, `
 SELECT d.id,d.created_at,p.full_name,jsonb_build_object('person',p.id,'client',p.client,'text',d.kind)
 FROM people.documents d JOIN people.cards p ON p.id=d.person_id WHERE NOT d.archived AND NOT p.archived
 AND strpos(regexp_replace(lower(d.series||d.number),'[[:space:]-]','','g'),q.document)>0`},
	{"investors", []string{"sales.investors"}, `
 SELECT i.id,i.created_at,coalesce(nullif(i.nickname,''),p.full_name),jsonb_build_object('text',p.full_name,'archived',i.archived_at IS NOT NULL)
 FROM sales.investors i JOIN people.cards p ON p.id=i.person_id
 WHERE strpos(lower(concat_ws(' ',i.nickname,p.full_name)),q.term)>0 OR EXISTS(
 SELECT FROM people.contacts a WHERE a.person_id=i.person_id AND a.kind='phone' AND strpos(a.value,q.phone)>0)`},
	{"payments", []string{"sales.read"}, `
 SELECT p.request_key,p.recorded_at,c.customer,jsonb_build_object('contract',c.id,'number',c.number,'amount',p.amount,'day',p.paid_on,
 'terminated',EXISTS(SELECT FROM sales.terminations t WHERE t.contract_id=c.id),
 'reversed',EXISTS(SELECT FROM sales.cash_operations r WHERE r.reversal_of=p.request_key),
 'text',CASE WHEN p.is_initial THEN 'Аванс' ELSE p.method_label END)
 FROM sales.payments p JOIN sales.contracts c ON c.id=p.contract_id
 WHERE strpos(lower(concat_ws(' ',c.customer,'№'||c.number,p.paid_on,to_char(p.paid_on,'DD.MM.YYYY'),p.note,p.method_label,
 CASE WHEN p.is_initial THEN 'Первоначальный взнос аванс' ELSE 'Платёж платеж' END)),q.term)>0 OR strpos((p.amount/100.0)::text,q.amount)>0`},
	{"cash", []string{"sales.cash"}, `
 SELECT o.id,o.created_at,t.title,jsonb_build_object('amount',o.amount,'day',o.occurred_on,'number',c.number,
 'contract',c.id,'terminated',EXISTS(SELECT FROM sales.terminations x WHERE x.contract_id=c.id),
 'text',concat_ws(' · ',i.name,o.memo),'author',o.author,'accounts',concat_ws(' → ',a.name,b.name),
 'reversed',r.id IS NOT NULL,'reversal',o.reversal_of IS NOT NULL)
 FROM sales.cash_operations o JOIN sales.operation_types t ON t.code=o.kind
 LEFT JOIN sales.cash_accounts a ON a.id=o.from_account_id LEFT JOIN sales.cash_accounts b ON b.id=o.to_account_id
 LEFT JOIN sales.investor_names i ON i.id=o.investor_id LEFT JOIN sales.contracts c ON c.id=o.contract_id
 LEFT JOIN sales.cash_operations r ON r.reversal_of=o.id
 WHERE strpos(lower(concat_ws(' ',t.title,i.name,c.customer,'№'||c.number,a.name,b.name,o.memo,o.author,o.occurred_on,
 to_char(o.occurred_on,'DD.MM.YYYY'),CASE WHEN o.reversal_of IS NOT NULL THEN 'Отмена' END)),q.term)>0 OR strpos((o.amount/100.0)::text,q.amount)>0`},
	{"clientComments", []string{"people.read"}, `
 SELECT x.id,x.created_at,p.full_name,jsonb_build_object('person',p.id,'text',x.body,'author',x.author_name)
 FROM people.comments x JOIN people.cards p ON p.client_id=x.subject_id WHERE strpos(lower(x.body),q.term)>0`},
	{"contractComments", []string{"sales.read"}, `
 SELECT x.id,x.created_at,c.customer,jsonb_build_object('contract',c.id,'number',c.number,'text',x.body,'author',x.author_name,
 'terminated',EXISTS(SELECT FROM sales.terminations t WHERE t.contract_id=c.id))
 FROM sales.comments x JOIN sales.contracts c ON c.id=x.subject_id WHERE strpos(lower(x.body),q.term)>0`},
}

func (m *module) globalSearch(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	var in struct{ Search, Kind string }
	if httpapi.DecodeJSON(w, r, &in) != nil || strings.TrimSpace(in.Search) == "" || len(in.Search) > 1024 {
		httpapi.WriteError(w, 400, "Проверьте поисковый запрос")
		return
	}
	var parts []string
	for _, s := range searchSources {
		if in.Kind != "" && s.kind != in.Kind {
			continue
		}
		if !m.host.Authorize(r.Context(), sdk.Policy{Rules: s.rules}, sdk.Attributes{}) {
			continue
		}
		parts = append(parts, `SELECT '`+s.kind+`' kind,v.* FROM q CROSS JOIN LATERAL (`+s.sql+`) v(id,stamp,title,info)`)
	}
	if len(parts) == 0 {
		httpapi.WriteError(w, 403, "Нет доступа к поиску")
		return
	}
	page := httpapi.ParsePage(r, 24, 80)
	term := strings.TrimSpace(in.Search)
	phone := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", "+", "").Replace(term)
	if len(phone) == 11 && phone[0] == '8' {
		phone = "7" + phone[1:]
	}
	m.query(w, r, `WITH q AS (SELECT lower($1::text) term,nullif($2::text,'') phone,
 nullif(regexp_replace(lower($1),'[[:space:]-]','','g'),'') document,
 nullif(replace(regexp_replace($1,'[[:space:]₽]','','g'),',','.'),'') amount),
 hits AS (`+strings.Join(parts, " UNION ALL ")+`),
 ranked AS (SELECT kind||':'||id AS id,id AS target,kind,title,info,stamp,
 row_number() OVER(PARTITION BY kind ORDER BY stamp DESC,id) AS pos FROM hits)
 SELECT json_build_object('total',(SELECT count(*) FROM hits),'items',coalesce(json_agg(t ORDER BY pos,kind),'[]'))
 FROM (SELECT * FROM ranked ORDER BY pos,kind LIMIT $3 OFFSET $4)t`, term, phone, page.Limit, page.Offset)
}
