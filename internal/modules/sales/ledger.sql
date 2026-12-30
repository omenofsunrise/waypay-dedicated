CREATE TABLE sales.adjustments (
 contract_id uuid NOT NULL, module text NOT NULL, revision bigint NOT NULL,
 num int NOT NULL CHECK(num>0), delta bigint NOT NULL CHECK(delta<>0),
 reason text NOT NULL CHECK(length(btrim(reason)) BETWEEN 1 AND 200),
 PRIMARY KEY(contract_id,module,revision,num),
 FOREIGN KEY(contract_id,module,revision) REFERENCES sales.stage_history,
 FOREIGN KEY(contract_id,num) REFERENCES sales.schedule
);
CREATE TABLE sales.allocations (
 payment_id uuid REFERENCES sales.payments(request_key),
 contract_id uuid NOT NULL, num int NOT NULL, amount bigint NOT NULL CHECK(amount>0),
 PRIMARY KEY(payment_id,num),
 FOREIGN KEY(contract_id,num) REFERENCES sales.schedule
);
CREATE INDEX allocations_line ON sales.allocations(contract_id,num);
CREATE TRIGGER fixed BEFORE UPDATE OR DELETE ON sales.allocations
 FOR EACH ROW EXECUTE FUNCTION sales.guard();
CREATE TRIGGER fixed BEFORE UPDATE OR DELETE ON sales.adjustments
 FOR EACH ROW EXECUTE FUNCTION sales.guard();

-- Intersect cumulative ranges to preserve FIFO coverage of pre-migration receipts.
WITH receipts AS (
 SELECT contract_id,request_key,amount,sum(amount) OVER(
 PARTITION BY contract_id ORDER BY is_initial DESC,recorded_at,request_key) AS finish
 FROM sales.payments
), lines AS (
 SELECT contract_id,num,amount,sum(amount) OVER(PARTITION BY contract_id ORDER BY num) AS finish
 FROM sales.schedule
)
INSERT INTO sales.allocations
 SELECT r.request_key,r.contract_id,l.num,
 least(r.finish,l.finish)-greatest(r.finish-r.amount,l.finish-l.amount)
 FROM receipts r JOIN lines l USING(contract_id)
 WHERE r.finish>l.finish-l.amount AND l.finish>r.finish-r.amount;

CREATE OR REPLACE VIEW sales.effective_schedule AS
 SELECT l.contract_id,l.num,
 l.amount + coalesce((SELECT sum(a.delta) FROM sales.adjustments a
 WHERE a.contract_id=l.contract_id AND a.num=l.num),0)::bigint AS amount,
 l.due AS original_due,
 l.due + coalesce((SELECT sum(d.days) FROM sales.deferrals d
 WHERE d.contract_id=l.contract_id AND d.first_num<=l.num),0)::int AS due,
 l.amount AS original_amount,
 coalesce((SELECT sum(p.amount) FROM sales.allocations p
 WHERE p.contract_id=l.contract_id AND p.num=l.num),0)::bigint AS covered
 FROM sales.schedule l;

CREATE OR REPLACE VIEW sales.registry AS
 SELECT h.id,h.number,h.client_id,h.customer,h.signed,h.first,h.months,h.cost,
 h.total+a.delta AS total,h.initial,h.author,h.created_at,h.goods,h.paid,h.balance+a.delta AS balance,
 t.terminated_at,t.author AS terminated_by,f.contract_id IS NOT NULL AS favorite,
 CASE WHEN t.contract_id IS NOT NULL THEN 0 ELSE
 coalesce((SELECT sum(amount-covered) FROM sales.effective_schedule
 WHERE contract_id=h.id AND due < (now() AT TIME ZONE 'Europe/Moscow')::date),0)::bigint END AS overdue,
 h.total AS original_total
 FROM sales.contract_history h
 CROSS JOIN LATERAL (SELECT coalesce(sum(delta),0)::bigint AS delta FROM sales.adjustments WHERE contract_id=h.id) a
 LEFT JOIN sales.terminations t ON t.contract_id=h.id
 LEFT JOIN sales.favorites f ON f.contract_id=h.id;
CREATE OR REPLACE VIEW sales.summary AS SELECT * FROM sales.registry WHERE terminated_at IS NULL;

-- Only the stage's own handler may consume its revision, once per line.
CREATE FUNCTION sales.adjust_line(envelope jsonb, extension_id text, line_num int, change_amount bigint, description text)
RETURNS boolean LANGUAGE plpgsql AS $$
DECLARE
 target uuid := (envelope #>> '{payload,id}')::uuid;
 rev bigint := (envelope #>> '{payload,revision}')::bigint;
BEGIN
 IF envelope->>'event' IS DISTINCT FROM 'sales.stage.v1'
 OR envelope #>> '{payload,module}' IS DISTINCT FROM extension_id
 OR NOT EXISTS (SELECT FROM sales.effective_schedule l JOIN sales.summary s ON s.id=l.contract_id
 WHERE l.contract_id=target AND l.num=line_num AND l.num>0 AND l.amount>l.covered
 AND change_amount BETWEEN l.covered-l.amount AND 999999999999-s.total AND change_amount<>0)
 THEN RETURN false; END IF;
 INSERT INTO sales.adjustments VALUES(target,extension_id,rev,line_num,change_amount,description)
 ON CONFLICT DO NOTHING;
 RETURN FOUND;
END
$$;

-- Optional ordering chosen by a transaction handler. The core fills the rest in FIFO order.
CREATE TABLE sales.payment_priority (
 payment_id uuid PRIMARY KEY REFERENCES sales.payments(request_key),
 priority int[] NOT NULL CHECK(cardinality(priority) BETWEEN 1 AND 120 AND array_ndims(priority)=1)
);
CREATE TRIGGER fixed BEFORE UPDATE OR DELETE ON sales.payment_priority
 FOR EACH ROW EXECUTE FUNCTION sales.guard();

CREATE FUNCTION sales.apply_payment(receipt uuid) RETURNS void LANGUAGE plpgsql AS $$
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
 WHERE contract_id=p.contract_id AND amount>covered
 ORDER BY num=0 DESC,array_position(priority_order,num) NULLS LAST,num LOOP
   portion := least(remaining,line.available);
   INSERT INTO sales.allocations VALUES(receipt,p.contract_id,line.num,portion);
   remaining := remaining-portion;
   EXIT WHEN remaining=0;
 END LOOP;
 IF remaining<>0 THEN RAISE EXCEPTION 'Unallocated payment' USING ERRCODE='23514'; END IF;
END
$$;
CREATE OR REPLACE FUNCTION sales.defer_schedule(event_data jsonb, extension_id text, duration_days int)
RETURNS boolean LANGUAGE plpgsql AS $$
DECLARE
 target uuid := (event_data #>> '{payload,id}')::uuid;
 rev bigint := (event_data #>> '{payload,revision}')::bigint;
 first_open int;
BEGIN
 IF event_data->>'event' IS DISTINCT FROM 'sales.stage.v1'
 OR event_data #>> '{payload,module}' IS DISTINCT FROM extension_id
 OR duration_days IS NULL OR duration_days NOT BETWEEN 1 AND 3650 THEN RETURN false; END IF;
 SELECT min(num) INTO first_open FROM sales.effective_schedule
 WHERE contract_id=target AND num>0 AND amount>covered;
 IF first_open IS NULL OR EXISTS(
   SELECT FROM sales.effective_schedule WHERE contract_id=target AND due+duration_days>date '9999-12-31'
 ) THEN RETURN false; END IF;
 INSERT INTO sales.deferrals VALUES(target,extension_id,rev,first_open,duration_days)
 ON CONFLICT DO NOTHING;
 RETURN FOUND;
END
$$;
