package sales

import (
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/internal/modules/people"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

func (m *module) investors(w http.ResponseWriter, r *http.Request) {
	const details = `
 SELECT i.*,coalesce(nullif(i.nickname,''),p.full_name) name,p.full_name,a.balance,
 CASE WHEN i.investor_kind='own_company' THEN
 (SELECT row_to_json(budget) FROM sales.company_budget budget) END budget,
 (SELECT value FROM people.contacts WHERE person_id=i.person_id AND kind='phone' ORDER BY is_primary DESC LIMIT 1) phone,
 (SELECT share*100 FROM sales.investor_share_history WHERE investor_id=i.id AND effective_on<=(now() AT TIME ZONE 'Europe/Moscow')::date ORDER BY effective_on DESC LIMIT 1) percent,
 (SELECT count(*) FROM sales.investor_share_history WHERE investor_id=i.id) history_total,
 coalesce(b.capital,0) capital,coalesce(b.profit,0) profit
 FROM selected i JOIN sales.cash_balances a ON a.id=i.account_id LEFT JOIN people.cards p ON p.id=i.person_id
 LEFT JOIN LATERAL (SELECT sum(CASE WHEN reversal_of IS NULL THEN amount ELSE -amount END * CASE WHEN kind='investment' THEN 1 ELSE -1 END) FILTER(WHERE kind IN ('investment','capital_return','capital_to_budget')) capital,
 sum(CASE WHEN from_account_id IS NULL THEN -amount ELSE amount END) FILTER(WHERE kind='profit_payout') profit
 FROM sales.cash_operations WHERE investor_id=i.id)b ON true`
	q := r.URL.Query()
	if !q.Has("limit") && !q.Has("offset") {
		m.query(w, r, `WITH selected AS (SELECT i.*, coalesce((SELECT json_agg(json_build_object('date',effective_on,'percent',share*100,'actor',recorded_by) ORDER BY effective_on DESC) FROM sales.investor_share_history WHERE investor_id=i.id),'[]') history FROM sales.investors i)
 SELECT coalesce(json_agg(t ORDER BY investor_kind,name,id),'[]') FROM (`+details+`)t`)
		return
	}
	page := httpapi.ParsePage(r, 30, 100)
	m.query(w, r, `WITH matches AS (
 SELECT i.id,coalesce(nullif(i.nickname,''),p.full_name) AS name
 FROM sales.investors i LEFT JOIN people.cards p ON p.id=i.person_id
 WHERE $3::boolean AND ($6='' OR i.id::text=$6) AND i.investor_kind='person' AND (i.archived_at IS NOT NULL)=$1
 AND ($2='' OR strpos(lower(concat_ws(' ',i.nickname,p.full_name)),lower($2))>0 OR EXISTS(
 SELECT FROM people.contacts c WHERE c.person_id=i.person_id AND c.kind='phone' AND strpos(c.value,$2)>0))
 ), selected AS (
 SELECT i.* FROM sales.investors i WHERE i.investor_kind='own_company'
 OR i.id IN (SELECT id FROM matches ORDER BY name,id LIMIT $4 OFFSET $5)
 ), result AS (`+details+`)
 SELECT json_build_object('company',(SELECT row_to_json(c) FROM result c WHERE investor_kind='own_company'),
 'total',(SELECT count(*) FROM matches),
 'items',coalesce(json_agg(t ORDER BY name,id) FILTER (WHERE investor_kind='person'),'[]')) FROM result t`,
		q.Get("archived") == "true", strings.TrimSpace(q.Get("search")), q.Get("companyOnly") != "true", page.Limit, page.Offset, q.Get("id"))
}

func (m *module) shareHistory(w http.ResponseWriter, r *http.Request) {
	page := httpapi.ParsePage(r, 30, 100)
	m.query(w, r, `SELECT json_build_object(
 'total',(SELECT count(*) FROM sales.investor_share_history WHERE investor_id=i.id),
 'items',coalesce((SELECT json_agg(x ORDER BY date DESC) FROM (
 SELECT effective_on AS date,share*100 AS percent,recorded_by AS actor,effective_on::text AS id
 FROM sales.investor_share_history WHERE investor_id=i.id
 ORDER BY effective_on DESC LIMIT $2 OFFSET $3) x),'[]'))
 FROM sales.investors i WHERE i.id=$1`, r.PathValue("id"), page.Limit, page.Offset)
}

type shareInput struct {
	Date    string `json:"date"`
	Percent string `json:"percent"`
}

var percentage = regexp.MustCompile(`^([0-9]{1,2}(\.[0-9]{1,8})?|100(\.0{1,8})?)$`)

func (s shareInput) valid() bool { return !day(s.Date).IsZero() && percentage.MatchString(s.Percent) }
func (m *module) addInvestor(w http.ResponseWriter, r *http.Request) {
	var v struct {
		shareInput
		Investment int64            `json:"investment"`
		Kind       string           `json:"kind"`
		Person     string           `json:"person_id"`
		New        *people.Identity `json:"person"`
		Nickname   string           `json:"nickname"`
	}
	if httpapi.DecodeJSON(w, r, &v) != nil || !v.valid() || len([]rune(v.Nickname)) > 120 {
		httpapi.WriteError(w, 422, "Проверьте данные инвестора, дату и долю от 0 до 100%")
		return
	}
	v.Nickname = strings.TrimSpace(v.Nickname)
	ctx := r.Context()
	if v.Investment <= 0 || v.Nickname == "" || (v.Kind != "" && v.Kind != "person") {
		httpapi.WriteError(w, 422, "Укажите никнейм и положительную сумму инвестиции")
		return
	}
	v.Kind = "person"
	if !m.host.Authorize(ctx, sdk.Policy{Rules: []string{"people.read", "people.manage"}}, sdk.Attributes{}) {
		httpapi.WriteError(w, 403, "Нужны права на справочник людей")
		return
	}
	if (v.New != nil && v.Person != "") || (v.New == nil && !uuid(v.Person)) {
		httpapi.WriteError(w, 422, "Укажите одного человека")
		return
	}
	if v.New != nil {
		if err := v.New.Normalize(); err != nil {
			httpapi.WriteError(w, 422, err.Error())
			return
		}
	}
	tx, err := m.host.DB.BeginTx(ctx, nil)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	if v.New != nil {
		err = tx.QueryRowContext(ctx, "SELECT p.id FROM people.persons p JOIN people.contacts c ON c.person_id=p.id WHERE c.kind='phone' AND c.value=$1 AND p.last_name=$2 AND p.first_name=$3 AND p.middle_name=$4 AND NOT p.archived FOR UPDATE OF p", v.New.Phone, v.New.Last, v.New.First, v.New.Middle).Scan(&v.Person)
		if errors.Is(err, sql.ErrNoRows) {
			v.Person, err = v.New.Insert(ctx, tx)
		}
	}
	if err == nil && v.Person != "" {
		err = tx.QueryRowContext(ctx, "UPDATE people.persons SET revision=revision+1,updated_at=now() WHERE id=$1 AND NOT archived RETURNING id", v.Person).Scan(&v.Person)
		if err == nil {
			_, err = tx.ExecContext(ctx, "INSERT INTO people.person_roles VALUES($1,'investor') ON CONFLICT DO NOTHING", v.Person)
		}
	}
	var id, account, operation string
	if err == nil {
		err = tx.QueryRowContext(ctx, "INSERT INTO sales.investors(investor_kind,person_id,nickname) VALUES($1,nullif($2,'')::uuid,$3) RETURNING id,account_id", v.Kind, v.Person, v.Nickname).Scan(&id, &account)
	}
	if err == nil {
		_, err = tx.ExecContext(ctx, insertShare, id, v.Date, v.Percent, ctx.Value(rbac.UserKey).(rbac.User).ID)
	}
	if err == nil {
		err = tx.QueryRowContext(ctx, "INSERT INTO sales.cash_operations(id,kind,to_account_id,investor_id,amount,occurred_on,author) VALUES(gen_random_uuid(),'investment',$1,$2,$3,$4,$5) RETURNING id", account, id, v.Investment, v.Date, ctx.Value(rbac.UserKey).(rbac.User).ID).Scan(&operation)
	}
	if err == nil {
		err = m.cashEvent(ctx, tx, operation, "investment", "")
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, err)
		return
	}
	httpapi.WriteJSON(w, 201, map[string]string{"id": id, "account_id": account})
}

const insertShare = `INSERT INTO sales.investor_share_history(investor_id,effective_on,share,recorded_by)
 SELECT id,$2,$3::numeric/100,$4 FROM sales.investors WHERE id=$1 AND investor_kind='person' AND archived_at IS NULL FOR SHARE`

func (m *module) share(w http.ResponseWriter, r *http.Request) {
	var v shareInput
	if httpapi.DecodeJSON(w, r, &v) != nil || !v.valid() {
		httpapi.WriteError(w, 422, "Укажите дату и долю от 0 до 100%")
		return
	}
	m.query(w, r, insertShare+" RETURNING json_build_object('id',investor_id)", r.PathValue("id"), v.Date, v.Percent, r.Context().Value(rbac.UserKey).(rbac.User).ID)
}
func (m *module) archiveInvestor(w http.ResponseWriter, r *http.Request) {
	var v struct {
		Archived *bool `json:"archived"`
	}
	if httpapi.DecodeJSON(w, r, &v) != nil || v.Archived == nil {
		httpapi.WriteError(w, 422, "Проверьте состояние инвестора")
		return
	}
	m.query(w, r, "UPDATE sales.investors SET archived_at=CASE WHEN $2 THEN now() END WHERE id=$1 AND investor_kind='person' RETURNING json_build_object('id',id)", r.PathValue("id"), *v.Archived)
}
