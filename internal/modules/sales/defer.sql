-- One immutable adjustment per stage transition. Paid instalments keep their dates.
CREATE TABLE sales.deferrals (
 contract_id uuid NOT NULL,
 module text NOT NULL,
 revision bigint NOT NULL,
 first_num int NOT NULL CHECK(first_num>0),
 days int NOT NULL CHECK(days BETWEEN 1 AND 3650),
 PRIMARY KEY(contract_id,module,revision),
 FOREIGN KEY(contract_id,module,revision) REFERENCES sales.stage_history,
 FOREIGN KEY(contract_id,first_num) REFERENCES sales.schedule
);
CREATE TRIGGER fixed BEFORE UPDATE OR DELETE ON sales.deferrals
 FOR EACH ROW EXECUTE FUNCTION sales.guard();

CREATE VIEW sales.effective_schedule AS
 SELECT l.contract_id,l.num,l.amount,l.due AS original_due,
 l.due + coalesce((SELECT sum(d.days) FROM sales.deferrals d
 WHERE d.contract_id=l.contract_id AND d.first_num<=l.num),0)::int AS due
 FROM sales.schedule l;

-- Called from the stage handler with the contract row already locked.
CREATE FUNCTION sales.defer_schedule(event_data jsonb, extension_id text, duration_days int)
RETURNS boolean LANGUAGE plpgsql AS $$
DECLARE
 target uuid := (event_data #>> '{payload,id}')::uuid;
 rev bigint := (event_data #>> '{payload,revision}')::bigint;
 first_open int;
BEGIN
 IF event_data->>'event' IS DISTINCT FROM 'sales.stage.v1'
 OR event_data #>> '{payload,module}' IS DISTINCT FROM extension_id
 OR duration_days IS NULL OR duration_days NOT BETWEEN 1 AND 3650 THEN RETURN false; END IF;
 SELECT min(num) INTO first_open FROM (
   SELECT num,sum(amount) OVER (ORDER BY num) AS accrued
   FROM sales.schedule WHERE contract_id=target
 ) lines JOIN sales.contract_history h ON h.id=target
 WHERE num>0 AND accrued>h.paid;
 IF first_open IS NULL OR EXISTS(
   SELECT FROM sales.effective_schedule WHERE contract_id=target AND due+duration_days>date '9999-12-31'
 ) THEN RETURN false; END IF;
 INSERT INTO sales.deferrals VALUES(target,extension_id,rev,first_open,duration_days)
 ON CONFLICT DO NOTHING;
 RETURN FOUND;
END
$$;

CREATE OR REPLACE VIEW sales.registry AS
 SELECT h.*, t.terminated_at, t.author AS terminated_by,
        f.contract_id IS NOT NULL AS favorite,
        CASE WHEN t.contract_id IS NOT NULL THEN 0
             ELSE greatest(0, (SELECT sum(amount) FROM sales.effective_schedule
                    WHERE contract_id=h.id AND due < (now() AT TIME ZONE 'Europe/Moscow')::date) - h.paid)
        END::bigint AS overdue
 FROM sales.contract_history h
 LEFT JOIN sales.terminations t ON t.contract_id=h.id
 LEFT JOIN sales.favorites f ON f.contract_id=h.id;
