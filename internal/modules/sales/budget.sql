INSERT INTO sales.operation_types VALUES
 ('capital_to_budget','Вывод в бюджет из инвестиции','transfer','investor'),
 ('profit_to_budget','Вывод в бюджет из дохода','transfer','investor'),
 ('budget_withdrawal','Вывод из бюджета','out','other');

INSERT INTO sales.cash_accounts(id,name,kind)
 VALUES ('00000000-0000-4000-8000-000000000003','Бюджет компании','cash');

CREATE OR REPLACE FUNCTION sales.check_investor_account() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
 account uuid;
 budget CONSTANT uuid := '00000000-0000-4000-8000-000000000003';
BEGIN
 IF NEW.reversal_of IS NOT NULL THEN RETURN NEW; END IF;
 IF NEW.contract_id IS NOT NULL THEN
  SELECT i.account_id INTO STRICT account FROM sales.contracts c JOIN sales.investors i ON i.id=c.investor_id WHERE c.id=NEW.contract_id;
 ELSIF NEW.investor_id IS NOT NULL THEN
  SELECT account_id INTO STRICT account FROM sales.investors WHERE id=NEW.investor_id;
 END IF;
 IF NEW.kind IN ('capital_to_budget','profit_to_budget') THEN
  IF NEW.from_account_id IS DISTINCT FROM account OR NEW.to_account_id IS DISTINCT FROM budget THEN
   RAISE EXCEPTION 'Invalid budget transfer' USING ERRCODE='23514';
  END IF;
 ELSIF NEW.kind='budget_withdrawal' THEN
  IF NEW.from_account_id IS DISTINCT FROM budget THEN
   RAISE EXCEPTION 'Invalid budget withdrawal' USING ERRCODE='23514';
  END IF;
 ELSIF budget IN (NEW.from_account_id,NEW.to_account_id)
    OR (account IS NOT NULL AND coalesce(NEW.to_account_id,NEW.from_account_id)<>account) THEN
  RAISE EXCEPTION 'Wrong investor account' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;

CREATE VIEW sales.company_budget AS
 SELECT a.id,a.name,coalesce(sum(e.delta),0) balance,
 coalesce(sum(e.delta) FILTER (WHERE o.kind IN ('capital_to_budget','profit_to_budget')),0) income,
 -coalesce(sum(e.delta) FILTER (WHERE o.kind='budget_withdrawal'),0) expenses
 FROM sales.cash_accounts a LEFT JOIN sales.cash_entries e ON e.account_id=a.id
 LEFT JOIN sales.cash_operations o ON o.id=e.id
 WHERE a.id='00000000-0000-4000-8000-000000000003' GROUP BY a.id;
