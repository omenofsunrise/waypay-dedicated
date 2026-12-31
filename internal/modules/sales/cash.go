package sales

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"net/http"
	"strings"
	"time"

	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/internal/rbac"
	"waypay_dedicated/sdk"
)

//go:embed cash.sql
var cashSQL string

//go:embed investor_accounts.sql
var investorAccountsSQL string

//go:embed investor_report.sql
var investorReportSQL string

func (m *module) investorReport(w http.ResponseWriter, r *http.Request) {
	m.query(w, r, investorReportSQL, r.PathValue("id"))
}

//go:embed budget.sql
var budgetSQL string

func (m *module) registerCash(c *sdk.Context) error {
	for _, route := range []struct {
		method, path, rule string
		handle             http.HandlerFunc
	}{
		{"GET", "/sales/investor-options", "sales.read", m.accounts},
		{"GET", "/sales/overview-cash", "sales.cash", m.overviewCash},
		{"GET", "/sales/cash", "sales.cash", m.journal},

		{"POST", "/sales/cash", "sales.cash", m.movement},
		{"POST", "/sales/cash/{id}/reverse", "sales.reverse", m.reverse},
		{"GET", "/sales/investors", "sales.investors", m.investors},
		{"POST", "/sales/investors", "sales.investors", m.addInvestor},
		{"GET", "/sales/investors/{id}/report", "sales.investors", m.investorReport},
		{"GET", "/sales/investors/{id}/shares", "sales.investors", m.shareHistory},
		{"POST", "/sales/investors/{id}/shares", "sales.investors", m.share},
		{"PUT", "/sales/investors/{id}/archive", "sales.investors", m.archiveInvestor},
	} {
		if err := c.RegisterRoute(sdk.Route{Method: route.method, Path: route.path, RequiredPerm: route.rule, Handler: func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "private, no-store")
			route.handle(w, r)
		}}); err != nil {
			return err
		}
	}
	return nil
}
func (m *module) postReceipt(ctx context.Context, tx *sql.Tx, key, account string) error {
	var kind string
	err := tx.QueryRowContext(ctx, `INSERT INTO sales.cash_operations(id,kind,to_account_id,amount,contract_id,occurred_on,author,memo)
 SELECT request_key,CASE WHEN is_initial THEN 'down_payment' ELSE 'installment' END,a.id,amount,contract_id,paid_on,author,note
 FROM sales.payments p JOIN sales.cash_accounts a ON a.id=$2 AND archived_at IS NULL
 WHERE request_key=$1 RETURNING kind`, key, account).Scan(&kind)
	if err != nil {
		return err
	}
	return m.cashEvent(ctx, tx, key, kind, "")
}
func (m *module) cashEvent(ctx context.Context, tx *sql.Tx, key, kind, source string) error {
	return m.host.PublishEvent(ctx, tx, "sales.cash.v1", map[string]string{"id": key, "kind": kind, "reversal_of": source})
}
func (m *module) accounts(w http.ResponseWriter, r *http.Request) {
	m.query(w, r, "SELECT coalesce(json_agg(t ORDER BY investor_kind,name),'[]') FROM (SELECT id,name,investor_kind FROM sales.investor_names WHERE archived_at IS NULL)t")
}
func (m *module) journal(w http.ResponseWriter, r *http.Request) {
	p := httpapi.ParsePage(r, 30, 100)
	m.query(w, r, `WITH entries AS (
 SELECT o.*,t.title,c.number,c.terminated_at IS NOT NULL terminated,c.balance=0 closed,
 r.id reversed_by,coalesce(nullif(i.nickname,''),p.full_name) investor
 FROM sales.cash_operations o JOIN sales.operation_types t ON t.code=o.kind
 LEFT JOIN sales.registry c ON c.id=o.contract_id
 LEFT JOIN sales.investors i ON i.id=o.investor_id LEFT JOIN people.cards p ON p.id=i.person_id
 LEFT JOIN sales.cash_operations r ON r.reversal_of=o.id
 WHERE ($1='' OR $1 IN(o.from_account_id::text,o.to_account_id::text)) AND ($2='' OR EXISTS(SELECT FROM sales.investors a WHERE a.id::text=$2 AND a.account_id IN(o.to_account_id,o.from_account_id))))
 SELECT json_build_object('accounts',(SELECT json_agg(a ORDER BY name) FROM (SELECT b.id,i.name,b.balance FROM sales.cash_balances b JOIN sales.investor_names i ON i.account_id=b.id
 UNION ALL SELECT id,name,balance FROM sales.company_budget)a),
 'investors',coalesce((SELECT json_agg(json_build_object('id',i.id,'name',coalesce(nullif(i.nickname,''),p.full_name))) FROM sales.investors i LEFT JOIN people.cards p ON p.id=i.person_id WHERE i.archived_at IS NULL),'[]'),
 'total',(SELECT count(*) FROM entries),
 'items',coalesce((SELECT json_agg(x ORDER BY occurred_on DESC,created_at DESC,id DESC) FROM (SELECT * FROM entries ORDER BY occurred_on DESC,created_at DESC,id DESC LIMIT $3 OFFSET $4)x),'[]'))`, r.URL.Query().Get("account"), r.URL.Query().Get("investor"), p.Limit, p.Offset)
}

type cashInput struct {
	Kind     string `json:"kind"`
	From     string `json:"from"`
	To       string `json:"to"`
	Investor string `json:"investor_id"`
	Contract string `json:"contract_id"`
	Amount   int64  `json:"amount"`
	Date     string `json:"date"`
	Memo     string `json:"memo"`
	Reopen   bool   `json:"reopen"`
}

func (m *module) movement(w http.ResponseWriter, r *http.Request) { m.writeCash(w, r, "") }
func (m *module) reverse(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuid(id) {
		httpapi.WriteError(w, 400, "Некорректная операция")
		return
	}
	m.writeCash(w, r, id)
}
func (m *module) writeCash(w http.ResponseWriter, r *http.Request, source string) {
	var v cashInput
	key := r.Header.Get("Idempotency-Key")
	if !uuid(key) || httpapi.DecodeJSON(w, r, &v) != nil || day(v.Date).IsZero() || len([]rune(v.Memo)) > 1000 {
		httpapi.WriteError(w, 422, "Проверьте дату и параметры операции")
		return
	}
	v.Memo = strings.TrimSpace(v.Memo)
	if source != "" {
		if v.Memo == "" || v.Amount != 0 || v.Kind+v.From+v.To+v.Contract+v.Investor != "" {
			httpapi.WriteError(w, 422, "Укажите причину отмены")
			return
		}
	} else if v.Amount <= 0 || v.Amount > maxAmount || v.Kind == "purchase" || v.Kind == "installment" || v.Kind == "down_payment" || v.Reopen || v.From == v.To {
		httpapi.WriteError(w, 422, "Проверьте сумму, вид операции и счета")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	actor := ctx.Value(rbac.UserKey).(rbac.User).ID
	tx, err := m.host.DB.BeginTx(ctx, nil)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", key); err != nil {
		fail(w, err)
		return
	}
	var same bool
	err = tx.QueryRowContext(ctx, `SELECT author=$2 AND occurred_on=$3 AND memo=$4 AND coalesce(reversal_of::text,'')=$5 AND
 ($5<>'' OR (kind=$6 AND amount=$7 AND coalesce(from_account_id::text,'')=$8 AND coalesce(to_account_id::text,'')=$9 AND coalesce(investor_id::text,'')=$10 AND coalesce(contract_id::text,'')=$11))
 FROM sales.cash_operations WHERE id=$1`, key, actor, v.Date, v.Memo, source, v.Kind, v.Amount, v.From, v.To, v.Investor, v.Contract).Scan(&same)
	if err == nil {
		if same {
			w.WriteHeader(204)
		} else {
			httpapi.WriteError(w, 409, "Ключ использован для другой операции")
		}
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		fail(w, err)
		return
	}
	if source != "" {
		var occurred string
		err = tx.QueryRowContext(ctx, `SELECT kind,amount,coalesce(to_account_id::text,''),coalesce(from_account_id::text,''),coalesce(investor_id::text,''),coalesce(contract_id::text,''),occurred_on::text FROM sales.cash_operations WHERE id=$1 AND reversal_of IS NULL FOR UPDATE`, source).Scan(&v.Kind, &v.Amount, &v.From, &v.To, &v.Investor, &v.Contract, &occurred)
		if err != nil {
			fail(w, err)
			return
		}
		if v.Date < occurred {
			httpapi.WriteError(w, 422, "Дата отмены не может быть раньше даты операции")
			return
		}
	}
	if v.Contract != "" {
		var closed bool
		if err = tx.QueryRowContext(ctx, "SELECT true FROM sales.contracts WHERE id=$1 FOR UPDATE", v.Contract).Scan(&closed); err != nil {
			fail(w, err)
			return
		}
		if source != "" && (v.Kind == "down_payment" || v.Kind == "purchase" || v.Kind == "installment") {
			if err = tx.QueryRowContext(ctx, "SELECT balance=0 AND terminated_at IS NULL FROM sales.registry WHERE id=$1", v.Contract).Scan(&closed); err != nil {
				fail(w, err)
				return
			}
			if closed && !v.Reopen {
				httpapi.WriteError(w, 409, "Подтвердите повторное открытие закрытого договора")
				return
			}
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO sales.cash_operations(id,kind,from_account_id,to_account_id,amount,investor_id,contract_id,occurred_on,author,memo,reversal_of)
 VALUES($1,$2,nullif($3,'')::uuid,nullif($4,'')::uuid,$5,nullif($6,'')::uuid,nullif($7,'')::uuid,$8,$9,$10,nullif($11,'')::uuid)`, key, v.Kind, v.From, v.To, v.Amount, v.Investor, v.Contract, v.Date, actor, v.Memo, source)
	if err == nil {
		err = m.cashEvent(ctx, tx, key, v.Kind, source)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(204)
}
