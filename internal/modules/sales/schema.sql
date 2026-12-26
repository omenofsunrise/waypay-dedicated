CREATE SCHEMA sales;
CREATE TABLE sales.contracts (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 request_key uuid NOT NULL UNIQUE,
 created_xid xid8 NOT NULL DEFAULT pg_current_xact_id(),
 fingerprint bytea NOT NULL,
 client_id uuid NOT NULL REFERENCES people.clients,
 customer text NOT NULL,
 supplier text NOT NULL CHECK(btrim(supplier)<>''),
 purchased date NOT NULL,
 signed date NOT NULL CHECK(signed>=purchased),
 first_payment date NOT NULL CHECK(first_payment>signed),
 months int NOT NULL CHECK(months BETWEEN 1 AND 120),
 cost bigint NOT NULL CHECK(cost>0),
 total bigint NOT NULL CHECK(total>0),
 initial bigint NOT NULL CHECK(initial>=0 AND initial<total),
 author text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sales_client ON sales.contracts(client_id);
CREATE TABLE sales.items (
 contract_id uuid REFERENCES sales.contracts,
 position int CHECK(position>0),
 name text NOT NULL CHECK(btrim(name)<>''),
 quantity int NOT NULL CHECK(quantity>0),
 buy bigint NOT NULL CHECK(buy>0),
 sell bigint NOT NULL CHECK(sell>0),
 PRIMARY KEY(contract_id,position)
);
CREATE TABLE sales.schedule (
 contract_id uuid REFERENCES sales.contracts,
 num int CHECK(num BETWEEN 0 AND 120),
 due date NOT NULL,
 amount bigint NOT NULL CHECK(amount>0),
 PRIMARY KEY(contract_id,num),
 UNIQUE(contract_id,due)
);
CREATE TABLE sales.guarantors (
 contract_id uuid REFERENCES sales.contracts,
 person_id uuid REFERENCES people.persons,
 name text NOT NULL,
 PRIMARY KEY(contract_id,person_id)
);
CREATE TABLE sales.deliveries (
 contract_id uuid PRIMARY KEY REFERENCES sales.contracts,
 delivered date NOT NULL,
 reference text NOT NULL CHECK(btrim(reference)<>''),
 delivered_by text NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE FUNCTION sales.guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP<>'INSERT' THEN RAISE EXCEPTION 'Зафиксированную сделку нельзя изменить' USING ERRCODE='23514'; END IF;
 IF TG_TABLE_NAME='deliveries' THEN
   IF NEW.delivered<(SELECT signed FROM sales.contracts WHERE id=NEW.contract_id)
     OR NEW.delivered>(now() AT TIME ZONE 'Europe/Moscow')::date THEN
     RAISE EXCEPTION 'Проверьте дату передачи' USING ERRCODE='23514';
   END IF;
 ELSIF NOT EXISTS(SELECT FROM sales.contracts WHERE id=NEW.contract_id AND created_xid=pg_current_xact_id()) THEN
   RAISE EXCEPTION 'Состав сделки зафиксирован' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER fixed BEFORE UPDATE OR DELETE ON sales.contracts FOR EACH ROW EXECUTE FUNCTION sales.guard();
CREATE TRIGGER fixed BEFORE INSERT OR UPDATE OR DELETE ON sales.items FOR EACH ROW EXECUTE FUNCTION sales.guard();
CREATE TRIGGER fixed BEFORE INSERT OR UPDATE OR DELETE ON sales.schedule FOR EACH ROW EXECUTE FUNCTION sales.guard();
CREATE TRIGGER fixed BEFORE INSERT OR UPDATE OR DELETE ON sales.guarantors FOR EACH ROW EXECUTE FUNCTION sales.guard();
CREATE TRIGGER fixed BEFORE INSERT OR UPDATE OR DELETE ON sales.deliveries FOR EACH ROW EXECUTE FUNCTION sales.guard();

CREATE FUNCTION sales.check_totals() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF (SELECT sum(quantity::numeric*buy) FROM sales.items WHERE contract_id=NEW.id) IS DISTINCT FROM NEW.cost
 OR (SELECT sum(quantity::numeric*sell) FROM sales.items WHERE contract_id=NEW.id) IS DISTINCT FROM NEW.total
 OR (SELECT sum(amount) FROM sales.schedule WHERE contract_id=NEW.id) IS DISTINCT FROM NEW.total
 OR (SELECT count(*) FROM sales.schedule WHERE contract_id=NEW.id AND num>0)<>NEW.months
 OR coalesce((SELECT amount FROM sales.schedule WHERE contract_id=NEW.id AND num=0),0)<>NEW.initial
 OR EXISTS(SELECT FROM (SELECT *,lag(due) OVER(ORDER BY num) prev FROM sales.schedule WHERE contract_id=NEW.id) t
 WHERE num>NEW.months OR due<=prev OR (num=0 AND due<>NEW.signed) OR (num>0 AND due<=NEW.signed))
 THEN RAISE EXCEPTION 'Проверьте состав сделки и график' USING ERRCODE='23514'; END IF;
 RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER totals AFTER INSERT ON sales.contracts DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION sales.check_totals();
CREATE VIEW sales.summary AS SELECT c.id,c.number,c.client_id,c.customer,c.supplier,c.purchased,c.signed,c.first_payment AS first,c.months,c.cost,c.total,c.initial,c.author,c.created_at,
 d.delivered,d.reference,d.delivered_by,d.recorded_at,
 (SELECT string_agg(name,', ' ORDER BY position) FROM sales.items WHERE contract_id=c.id) goods
 FROM sales.contracts c LEFT JOIN sales.deliveries d ON d.contract_id=c.id;
