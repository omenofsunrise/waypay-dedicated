CREATE TABLE sales.investors(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 investor_kind text NOT NULL CHECK(investor_kind IN ('person','own_company')),
 person_id uuid UNIQUE REFERENCES people.persons,
 nickname text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),
 archived_at timestamptz,
 CHECK((investor_kind='person')=(person_id IS NOT NULL)),
 CHECK(person_id IS NOT NULL OR btrim(nickname)<>'')
);
INSERT INTO sales.investors(investor_kind,person_id)
 SELECT 'person',person_id FROM people.person_roles WHERE role='investor';
CREATE TABLE sales.investor_share_history(
 investor_id uuid REFERENCES sales.investors,
 effective_on date NOT NULL,
 share numeric(12,10) NOT NULL CHECK(share BETWEEN 0 AND 1),
 recorded_by text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(investor_id,effective_on)
);
CREATE TRIGGER fixed BEFORE UPDATE OR DELETE ON sales.investor_share_history FOR EACH ROW EXECUTE FUNCTION sales.guard();

CREATE TABLE sales.cash_accounts(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 name text NOT NULL UNIQUE CHECK(btrim(name)<>''),
 kind text NOT NULL CHECK(kind IN ('cash','bank')),
 archived_at timestamptz
);
INSERT INTO sales.cash_accounts(id,name,kind) VALUES
 ('00000000-0000-4000-8000-000000000001','Основная касса','cash'),
 ('00000000-0000-4000-8000-000000000002','Расчётный счёт','bank');
CREATE TABLE sales.operation_types(
 code text PRIMARY KEY,title text NOT NULL,
 flow text NOT NULL CHECK(flow IN ('in','out','transfer')),
 subject text NOT NULL CHECK(subject IN ('loan','investor','other'))
);
INSERT INTO sales.operation_types VALUES
 ('opening_balance','Входящий остаток','in','other'),
 ('purchase','Оплата поставщику','out','loan'),
 ('down_payment','Первоначальный взнос','in','loan'),
 ('installment','Платёж по графику','in','loan'),
 ('investment','Вклад инвестора','in','investor'),
 ('capital_return','Возврат капитала инвестору','out','investor'),
 ('profit_payout','Выплата прибыли инвестору','out','investor'),
 ('expense','Расход компании','out','other'),
 ('transfer','Перевод между счетами','transfer','other');
CREATE TRIGGER fixed BEFORE UPDATE OR DELETE ON sales.operation_types FOR EACH ROW EXECUTE FUNCTION sales.guard();
CREATE TABLE sales.cash_operations(
 id uuid PRIMARY KEY, kind text NOT NULL REFERENCES sales.operation_types,
 from_account_id uuid REFERENCES sales.cash_accounts,
 to_account_id uuid REFERENCES sales.cash_accounts,
 amount bigint NOT NULL CHECK(amount>0),
 contract_id uuid REFERENCES sales.contracts,
 investor_id uuid REFERENCES sales.investors,
 reversal_of uuid UNIQUE REFERENCES sales.cash_operations,
 occurred_on date NOT NULL, created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 author text NOT NULL, memo text NOT NULL DEFAULT '',
 CHECK(from_account_id IS DISTINCT FROM to_account_id), CHECK(id<>reversal_of)
);
CREATE INDEX cash_time ON sales.cash_operations(occurred_on DESC,created_at DESC);
CREATE INDEX investor_cash ON sales.cash_operations(investor_id);
CREATE INDEX contract_cash ON sales.cash_operations(contract_id);
CREATE TRIGGER fixed BEFORE UPDATE OR DELETE ON sales.cash_operations FOR EACH ROW EXECUTE FUNCTION sales.guard();

-- Legacy receipts have no account. Preserve dates, authors and request keys.
INSERT INTO sales.cash_operations(id,kind,to_account_id,amount,contract_id,occurred_on,created_at,author,memo)
 SELECT request_key,CASE WHEN is_initial THEN 'down_payment' ELSE 'installment' END,
 CASE WHEN method IN ('transfer','card') THEN '00000000-0000-4000-8000-000000000002' ELSE '00000000-0000-4000-8000-000000000001' END::uuid,
 amount,contract_id,paid_on,recorded_at,author,note FROM sales.payments;
DROP INDEX sales.one_initial_payment;
ALTER TABLE sales.payments ADD CONSTRAINT payment_operation FOREIGN KEY(request_key) REFERENCES sales.cash_operations DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE sales.payments ADD UNIQUE(contract_id,request_key);
ALTER TABLE sales.allocations ADD FOREIGN KEY(contract_id,payment_id) REFERENCES sales.payments(contract_id,request_key);

CREATE VIEW sales.cash_entries AS
 SELECT id,from_account_id account_id,-amount delta FROM sales.cash_operations WHERE from_account_id IS NOT NULL
 UNION ALL SELECT id,to_account_id,amount FROM sales.cash_operations WHERE to_account_id IS NOT NULL;
CREATE VIEW sales.cash_balances AS SELECT a.*,coalesce(sum(delta),0) balance FROM sales.cash_accounts a
 LEFT JOIN sales.cash_entries e ON e.account_id=a.id GROUP BY a.id;

CREATE FUNCTION sales.check_cash() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE typ sales.operation_types%ROWTYPE; src sales.cash_operations%ROWTYPE;
BEGIN
 SELECT * INTO typ FROM sales.operation_types WHERE code=NEW.kind;
 IF NOT FOUND THEN RAISE EXCEPTION 'Unknown operation' USING ERRCODE='23514'; END IF;
 IF (typ.subject='loan')<>(NEW.contract_id IS NOT NULL) OR (typ.subject='investor')<>(NEW.investor_id IS NOT NULL)
 THEN RAISE EXCEPTION 'Invalid subject' USING ERRCODE='23514'; END IF;
 IF NEW.contract_id IS NOT NULL THEN
   PERFORM 1 FROM sales.contracts WHERE id=NEW.contract_id FOR UPDATE;
 END IF;
 IF NEW.reversal_of IS NOT NULL THEN
   SELECT * INTO STRICT src FROM sales.cash_operations WHERE id=NEW.reversal_of;
   IF src.reversal_of IS NOT NULL OR NEW.occurred_on<src.occurred_on OR btrim(NEW.memo)=''
    OR (NEW.kind,NEW.amount,NEW.from_account_id,NEW.to_account_id,NEW.contract_id,NEW.investor_id)
    IS DISTINCT FROM (src.kind,src.amount,src.to_account_id,src.from_account_id,src.contract_id,src.investor_id)
   THEN RAISE EXCEPTION 'Invalid reversal' USING ERRCODE='23514'; END IF;
 ELSE
   PERFORM 1 FROM sales.investors WHERE id=NEW.investor_id FOR SHARE;
   PERFORM 1 FROM sales.cash_accounts WHERE id IN (NEW.from_account_id,NEW.to_account_id) ORDER BY id FOR SHARE;
   IF typ.flow<> (CASE WHEN NEW.from_account_id IS NULL THEN 'in' WHEN NEW.to_account_id IS NULL THEN 'out' ELSE 'transfer' END)
    OR EXISTS(SELECT FROM sales.cash_accounts WHERE id IN (NEW.from_account_id,NEW.to_account_id) AND archived_at IS NOT NULL)
    OR EXISTS(SELECT FROM sales.investors WHERE id=NEW.investor_id AND archived_at IS NOT NULL)
    OR (NEW.contract_id IS NOT NULL AND NOT EXISTS(SELECT FROM sales.summary WHERE id=NEW.contract_id AND balance>0 AND signed<=NEW.occurred_on))
    OR (NEW.kind IN ('down_payment','installment') AND NOT EXISTS(
      SELECT FROM sales.payments WHERE request_key=NEW.id AND contract_id=NEW.contract_id AND amount=NEW.amount
      AND paid_on=NEW.occurred_on AND author=NEW.author AND is_initial=(NEW.kind='down_payment')))
   THEN RAISE EXCEPTION 'Invalid operation' USING ERRCODE='23514'; END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER validate_cash BEFORE INSERT ON sales.cash_operations FOR EACH ROW EXECUTE FUNCTION sales.check_cash();

CREATE VIEW sales.active_payments AS SELECT p.* FROM sales.payments p
 JOIN sales.cash_operations o ON o.id=p.request_key
 WHERE NOT EXISTS(SELECT FROM sales.cash_operations r WHERE r.reversal_of=p.request_key);
CREATE OR REPLACE VIEW sales.contract_history AS SELECT c.id,c.number,c.client_id,c.customer,c.signed,c.first_payment AS first,c.months,c.cost,c.total,c.initial,c.author,c.created_at,
 (SELECT string_agg(name,', ' ORDER BY position) FROM sales.items WHERE contract_id=c.id) goods,
 p.paid,c.total-p.paid AS balance
 FROM sales.contracts c CROSS JOIN LATERAL (
 SELECT coalesce(sum(amount),0)::bigint AS paid FROM sales.active_payments WHERE contract_id=c.id
 ) p;
CREATE OR REPLACE VIEW sales.effective_schedule AS
 SELECT l.contract_id,l.num,
 l.amount + coalesce((SELECT sum(a.delta) FROM sales.adjustments a
 WHERE a.contract_id=l.contract_id AND a.num=l.num),0)::bigint AS amount,
 l.due AS original_due,
 l.due + coalesce((SELECT sum(d.days) FROM sales.deferrals d
 WHERE d.contract_id=l.contract_id AND d.first_num<=l.num),0)::int AS due,
 l.amount AS original_amount,
 coalesce((SELECT sum(p.amount) FROM sales.allocations p
 WHERE p.contract_id=l.contract_id AND p.num=l.num AND NOT EXISTS(SELECT FROM sales.cash_operations r WHERE r.reversal_of=p.payment_id)),0)::bigint AS covered
 FROM sales.schedule l;

CREATE OR REPLACE VIEW sales.registry AS
 SELECT h.id,h.number,h.client_id,h.customer,h.signed,h.first,h.months,h.cost,
 h.total+a.delta AS total,h.initial,h.author,h.created_at,h.goods,h.paid,h.balance+a.delta AS balance,
 t.terminated_at,t.author AS terminated_by,f.contract_id IS NOT NULL AS favorite,
 CASE WHEN t.contract_id IS NOT NULL THEN 0 ELSE
 coalesce((SELECT sum(amount-covered) FROM sales.effective_schedule
 WHERE contract_id=h.id AND due < (now() AT TIME ZONE 'Europe/Moscow')::date),0)::bigint END AS overdue,
 h.total AS original_total,coalesce((SELECT covered FROM sales.effective_schedule WHERE contract_id=h.id AND num=0),0) AS initial_paid
 FROM sales.contract_history h
 CROSS JOIN LATERAL (SELECT coalesce(sum(delta),0)::bigint AS delta FROM sales.adjustments WHERE contract_id=h.id) a
 LEFT JOIN sales.terminations t ON t.contract_id=h.id
 LEFT JOIN sales.favorites f ON f.contract_id=h.id;
CREATE OR REPLACE VIEW sales.summary AS SELECT * FROM sales.registry WHERE terminated_at IS NULL;
CREATE OR REPLACE FUNCTION sales.apply_payment(receipt uuid) RETURNS void LANGUAGE plpgsql AS $$
DECLARE
 p sales.payments%ROWTYPE;
 priority_order int[];
 remaining bigint;
 line record;
 portion bigint;
BEGIN
 SELECT * INTO STRICT p FROM sales.payments WHERE request_key=receipt;
 SELECT priority INTO priority_order FROM sales.payment_priority WHERE payment_id=receipt;
 IF priority_order IS NOT NULL AND (p.is_initial OR cardinality(priority_order) <>
 (SELECT count(*) FROM sales.schedule WHERE contract_id=p.contract_id AND num>0 AND num=ANY(priority_order)))
 THEN RAISE EXCEPTION 'Invalid payment priority' USING ERRCODE='23514'; END IF;
 remaining := p.amount;
 FOR line IN SELECT num,amount-covered AS available FROM sales.effective_schedule
 WHERE contract_id=p.contract_id AND amount>covered AND (num=0)=p.is_initial
 ORDER BY num=0 DESC,array_position(priority_order,num) NULLS LAST,num LOOP
   portion := least(remaining,line.available);
   INSERT INTO sales.allocations VALUES(receipt,p.contract_id,line.num,portion);
   remaining := remaining-portion;
   EXIT WHEN remaining=0;
 END LOOP;
 IF remaining<>0 THEN RAISE EXCEPTION 'Unallocated payment' USING ERRCODE='23514'; END IF;
END
$$;

CREATE FUNCTION sales.check_receipt() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE k uuid; p sales.payments%ROWTYPE;
BEGIN
 IF TG_TABLE_NAME='payments' THEN k:=NEW.request_key; ELSE k:=NEW.payment_id; END IF;
 SELECT * INTO STRICT p FROM sales.payments WHERE request_key=k;
 IF NOT EXISTS(SELECT FROM sales.cash_operations WHERE id=k AND kind=CASE WHEN p.is_initial THEN 'down_payment' ELSE 'installment' END
 AND amount=p.amount AND contract_id=p.contract_id AND reversal_of IS NULL AND author=p.author AND occurred_on=p.paid_on)
 OR (SELECT sum(amount) FROM sales.allocations WHERE payment_id=k) IS DISTINCT FROM p.amount
 OR EXISTS(SELECT FROM sales.allocations WHERE payment_id=k AND (num=0)<>p.is_initial)
 OR EXISTS(SELECT FROM sales.effective_schedule WHERE contract_id=p.contract_id AND covered>amount)
 THEN RAISE EXCEPTION 'Invalid allocation' USING ERRCODE='23514'; END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER receipt_total AFTER INSERT ON sales.payments DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION sales.check_receipt();
CREATE CONSTRAINT TRIGGER allocation_total AFTER INSERT ON sales.allocations DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION sales.check_receipt();
