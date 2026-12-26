DROP TABLE sales.deliveries;
ALTER TABLE sales.contracts DROP COLUMN purchased;

CREATE OR REPLACE FUNCTION sales.guard() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP<>'INSERT' THEN
   RAISE EXCEPTION 'Зафиксированную сделку нельзя изменить' USING ERRCODE='23514';
 END IF;
 IF NOT EXISTS(SELECT FROM sales.contracts WHERE id=NEW.contract_id AND created_xid=pg_current_xact_id()) THEN
   RAISE EXCEPTION 'Состав сделки зафиксирован' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
