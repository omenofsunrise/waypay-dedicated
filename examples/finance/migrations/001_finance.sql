CREATE SCHEMA ext_finance;
CREATE FUNCTION ext_finance.adjust(envelope jsonb) RETURNS boolean LANGUAGE plpgsql AS $$
DECLARE
 action text := envelope #>> '{payload,code}';
 line record;
 delta bigint;
 reason text;
 applied boolean := false;
BEGIN
 IF envelope #>> '{payload,module}' IS DISTINCT FROM 'finance' THEN RETURN true; END IF;
 FOR line IN SELECT num,amount-covered AS outstanding FROM sales.effective_schedule
 WHERE contract_id=(envelope #>> '{payload,id}')::uuid AND num>0 AND amount>covered ORDER BY num LOOP
   CASE action
    WHEN 'fee' THEN delta:=round(line.outstanding*0.10); reason:='Штраф 10%';
    WHEN 'discount' THEN delta:=-round(line.outstanding*0.10); reason:='Скидка 10%';
    WHEN 'writeoff' THEN delta:=-line.outstanding; reason:='Списание остатка';
    ELSE RETURN false;
   END CASE;
   IF delta=0 THEN CONTINUE; END IF;
   IF NOT sales.adjust_line(envelope,'finance',line.num,delta,reason) THEN RETURN false; END IF;
   applied:=true;
 END LOOP;
 RETURN applied;
END
$$;

CREATE FUNCTION ext_finance.prioritize(envelope jsonb) RETURNS boolean LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO sales.payment_priority(payment_id,priority)
 SELECT p.request_key,array_agg(l.num ORDER BY l.num DESC)
 FROM sales.payments p JOIN sales.schedule l USING(contract_id)
 WHERE p.request_key=(envelope #>> '{payload,payment_id}')::uuid
 AND p.method='finance:reverse' AND l.num>0 GROUP BY p.request_key;
 RETURN true;
END
$$;
