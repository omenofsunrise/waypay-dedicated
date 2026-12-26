DROP VIEW sales.summary;
-- Keep historical purchase dates and deliveries for existing contracts.
ALTER TABLE sales.contracts ALTER COLUMN purchased DROP NOT NULL;
ALTER TABLE sales.deliveries ADD CONSTRAINT historical_only CHECK (false) NOT VALID;

CREATE TABLE sales.payments (
 request_key uuid PRIMARY KEY,
 contract_id uuid NOT NULL REFERENCES sales.contracts,
 paid_on date NOT NULL,
 amount bigint NOT NULL CHECK(amount>0),
 author text NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX payments_contract ON sales.payments(contract_id,paid_on);
CREATE TRIGGER fixed BEFORE UPDATE OR DELETE ON sales.payments FOR EACH ROW EXECUTE FUNCTION sales.guard();

CREATE VIEW sales.summary AS SELECT c.id,c.number,c.client_id,c.customer,c.signed,c.first_payment AS first,c.months,c.cost,c.total,c.initial,c.author,c.created_at,
 (SELECT string_agg(name,', ' ORDER BY position) FROM sales.items WHERE contract_id=c.id) goods,
 p.paid,c.total-p.paid AS balance
 FROM sales.contracts c CROSS JOIN LATERAL (
 SELECT coalesce(sum(amount),0)::bigint AS paid FROM sales.payments WHERE contract_id=c.id
 ) p;
