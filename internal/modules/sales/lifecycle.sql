CREATE TABLE sales.terminations (
 contract_id uuid PRIMARY KEY REFERENCES sales.contracts,
 author text NOT NULL,
 terminated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TRIGGER fixed BEFORE UPDATE OR DELETE ON sales.terminations
 FOR EACH ROW EXECUTE FUNCTION sales.guard();

CREATE TABLE sales.favorites (
 contract_id uuid PRIMARY KEY REFERENCES sales.contracts
);

-- Original figures remain available for historical inspection only.
ALTER VIEW sales.summary RENAME TO contract_history;
CREATE VIEW sales.registry AS
 SELECT h.*, t.terminated_at, t.author AS terminated_by,
        f.contract_id IS NOT NULL AS favorite,
        CASE WHEN t.contract_id IS NOT NULL THEN 0
             ELSE greatest(0, (SELECT sum(amount) FROM sales.schedule
                    WHERE contract_id=h.id AND due < (now() AT TIME ZONE 'Europe/Moscow')::date) - h.paid)
        END::bigint AS overdue
 FROM sales.contract_history h
 LEFT JOIN sales.terminations t ON t.contract_id=h.id
 LEFT JOIN sales.favorites f ON f.contract_id=h.id;

CREATE VIEW sales.summary AS SELECT * FROM sales.registry WHERE terminated_at IS NULL;
