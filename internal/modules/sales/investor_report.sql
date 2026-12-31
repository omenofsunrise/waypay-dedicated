-- Monetary values are kopecks. Keep each investor's contracts, cash and
-- distributions separate, including when rolling up the company's share.
WITH target AS (
 SELECT * FROM sales.investor_names WHERE id=$1
), owners AS (
 SELECT i.id, i.investor_kind,
   (SELECT h.share FROM sales.investor_share_history h
    WHERE h.investor_id=i.id AND h.effective_on <= (now() AT TIME ZONE 'Europe/Moscow')::date
    ORDER BY h.effective_on DESC LIMIT 1) AS share
 FROM sales.investors i JOIN target t ON t.id=i.id OR t.investor_kind='own_company'
), contracts AS (
 SELECT s.investor_id,
   s.balance,s.overdue,s.total-s.cost AS expected,
   coalesce((SELECT h.share FROM sales.investor_share_history h
     WHERE h.investor_id=s.investor_id AND h.effective_on<=s.signed
     ORDER BY h.effective_on DESC LIMIT 1),0) AS contract_share,
   CASE WHEN s.total>s.initial THEN
     round((s.total-s.cost)::numeric * (s.paid-s.initial_paid)/(s.total-s.initial))
     ELSE 0 END AS earned
 FROM sales.funded_contracts s JOIN owners i ON i.id=s.investor_id
 WHERE s.terminated_at IS NULL
), portfolio AS (
 SELECT investor_id,count(*) FILTER (WHERE balance>0) AS open_count,
   sum(overdue) overdue,sum(expected) expected,sum(earned) earned,
   sum(round(expected*contract_share)) expected_share,
   sum(round(earned*contract_share)) earned_share
 FROM contracts GROUP BY investor_id
), flows AS (
 SELECT o.investor_id,
   sum(CASE WHEN kind='investment' THEN amount ELSE -amount END)
     FILTER (WHERE kind IN ('investment','capital_return','capital_to_budget')) AS capital,
   sum(amount) FILTER (WHERE kind='profit_payout') AS payout,
   sum(amount) FILTER (WHERE kind='profit_to_budget') AS withdrawn
 FROM sales.cash_operations o JOIN owners i ON i.id=o.investor_id
 WHERE o.reversal_of IS NULL AND NOT EXISTS (
   SELECT FROM sales.cash_operations rev WHERE rev.reversal_of=o.id)
 GROUP BY o.investor_id
), amounts AS (
 SELECT i.*,coalesce(p.open_count,0) open_count,coalesce(p.overdue,0) overdue,
   coalesce(f.capital,0) capital,coalesce(f.payout,0) payout,coalesce(f.withdrawn,0) withdrawn,
   coalesce(p.expected,0) expected,coalesce(p.earned,0) earned,
   coalesce(p.expected_share,0) AS expected_share,
   coalesce(p.earned_share,0) AS earned_share
 FROM owners i LEFT JOIN portfolio p ON p.investor_id=i.id LEFT JOIN flows f ON f.investor_id=i.id
), split AS (
 SELECT a.*,expected-expected_share AS company_expected,
   earned-earned_share-withdrawn AS company_current
 FROM amounts a
)
SELECT json_build_object(
 'id',t.id,'name',t.name,'company',t.investor_kind='own_company','archived',t.archived_at IS NOT NULL,
 'account',t.account_id,'budget',(SELECT id FROM sales.company_budget),
 'balance',b.balance,'capital',s.capital,'open_count',s.open_count,'overdue',s.overdue,'percent',s.share*100,
 'payout',s.payout,'withdrawn',s.withdrawn,
 'investor_expected',s.expected_share,'investor_current',s.earned_share-s.payout,
 'company_expected',s.company_expected,'company_current',s.company_current,
 'partners_expected',CASE WHEN t.investor_kind='own_company' THEN
   (SELECT coalesce(sum(company_expected),0) FROM split WHERE investor_kind='person') END,
 'partners_current',CASE WHEN t.investor_kind='own_company' THEN
   (SELECT coalesce(sum(company_current),0) FROM split WHERE investor_kind='person') END
)
FROM target t JOIN split s ON s.id=t.id JOIN sales.cash_balances b ON b.id=t.account_id
