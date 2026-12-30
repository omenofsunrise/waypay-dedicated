CREATE SCHEMA ext_till;

CREATE TABLE ext_till.receipts (
    payment_id uuid PRIMARY KEY REFERENCES sales.payments(request_key),
    receipt text NOT NULL UNIQUE CHECK(length(receipt) BETWEEN 1 AND 64),
    amount bigint NOT NULL CHECK(amount > 0),
    actor text NOT NULL
);

CREATE FUNCTION ext_till.record_payment(envelope jsonb) RETURNS boolean
LANGUAGE plpgsql AS $$
DECLARE
    payment sales.payments%ROWTYPE;
    code text;
BEGIN
    SELECT * INTO STRICT payment FROM sales.payments
    WHERE request_key = (envelope #>> '{payload,payment_id}')::uuid;
    IF payment.method <> 'till:terminal' THEN RETURN true; END IF;
    code := btrim(payment.extra ->> 'wp:till:receipt');
    IF code IS NULL OR length(code) NOT BETWEEN 1 AND 64 THEN RETURN false; END IF;
    INSERT INTO ext_till.receipts(payment_id, receipt, amount, actor)
    VALUES (payment.request_key, code, payment.amount, envelope ->> 'actor')
    ON CONFLICT (receipt) DO NOTHING;
    RETURN FOUND;
END
$$;

CREATE VIEW ext_till.active_receipts AS
    SELECT r.* FROM ext_till.receipts r
    JOIN sales.payments p ON p.request_key = r.payment_id
    WHERE NOT EXISTS (SELECT FROM sales.terminations t WHERE t.contract_id = p.contract_id);
