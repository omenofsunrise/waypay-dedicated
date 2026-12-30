-- Existing contracts belong to the company until the first explicitly funded sale.
CREATE UNIQUE INDEX one_company_investor ON sales.investors(investor_kind) WHERE investor_kind='own_company';
UPDATE sales.investors SET archived_at=NULL WHERE investor_kind='own_company';
INSERT INTO sales.investors(id,investor_kind,nickname)
 SELECT '00000000-0000-4000-8000-000000000001','own_company','Своя компания'
 WHERE NOT EXISTS(SELECT FROM sales.investors WHERE investor_kind='own_company');
ALTER TABLE sales.investors ADD CONSTRAINT active_company CHECK(investor_kind<>'own_company' OR archived_at IS NULL);
ALTER TABLE sales.investors ADD COLUMN account_id uuid UNIQUE REFERENCES sales.cash_accounts;
UPDATE sales.investors SET account_id='00000000-0000-4000-8000-000000000001' WHERE investor_kind='own_company';
INSERT INTO sales.cash_accounts(id,name,kind)
 SELECT id,'Касса · '||id::text,'cash' FROM sales.investors WHERE account_id IS NULL;
UPDATE sales.investors SET account_id=id WHERE account_id IS NULL;
ALTER TABLE sales.investors ALTER COLUMN account_id SET NOT NULL;
-- Historical entries remain on their original accounts.
DELETE FROM sales.cash_accounts a WHERE NOT EXISTS (SELECT FROM sales.investors i WHERE i.account_id=a.id)
 AND NOT EXISTS(SELECT FROM sales.cash_entries e WHERE e.account_id=a.id);
UPDATE sales.cash_accounts a SET archived_at=now() WHERE NOT EXISTS(SELECT FROM sales.investors i WHERE i.account_id=a.id);

CREATE FUNCTION sales.investor_account() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' THEN
  INSERT INTO sales.cash_accounts(name,kind) VALUES('Касса · '||NEW.id::text,'cash') RETURNING id INTO NEW.account_id;
 ELSIF TG_OP='DELETE' OR NEW.account_id<>OLD.account_id OR NEW.investor_kind<>OLD.investor_kind THEN
  RAISE EXCEPTION 'Investor account is permanent' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER linked_account BEFORE INSERT OR UPDATE OR DELETE ON sales.investors
 FOR EACH ROW EXECUTE FUNCTION sales.investor_account();

CREATE FUNCTION sales.ensure_company() RETURNS void LANGUAGE plpgsql AS $$
BEGIN
 PERFORM pg_advisory_xact_lock(770207144235);
 IF NOT EXISTS(SELECT FROM sales.investors WHERE investor_kind='own_company') THEN
  INSERT INTO sales.investors(investor_kind,nickname) VALUES('own_company','Своя компания');
 END IF;
END $$;

DO $$
DECLARE company uuid;
BEGIN
 SELECT id INTO STRICT company FROM sales.investors WHERE investor_kind='own_company';
 EXECUTE format('ALTER TABLE sales.contracts ADD COLUMN investor_id uuid NOT NULL DEFAULT %L REFERENCES sales.investors',company);
 ALTER TABLE sales.contracts ALTER COLUMN investor_id DROP DEFAULT;
END $$;
CREATE INDEX contracts_investor ON sales.contracts(investor_id);
CREATE VIEW sales.investor_names AS
 SELECT i.id,i.account_id,i.archived_at,i.investor_kind,coalesce(nullif(i.nickname,''),p.full_name) AS name
 FROM sales.investors i LEFT JOIN people.cards p ON p.id=i.person_id;
CREATE VIEW sales.funded_contracts AS
 SELECT r.*,i.id investor_id,i.name investor_name FROM sales.registry r
 JOIN sales.contracts c ON c.id=r.id JOIN sales.investor_names i ON i.id=c.investor_id;

CREATE FUNCTION sales.check_investor_account() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE account uuid;
BEGIN
 IF NEW.reversal_of IS NOT NULL THEN RETURN NEW; END IF;
 IF NEW.contract_id IS NOT NULL THEN
  SELECT i.account_id INTO STRICT account FROM sales.contracts c JOIN sales.investors i ON i.id=c.investor_id WHERE c.id=NEW.contract_id;
 ELSIF NEW.investor_id IS NOT NULL THEN
  SELECT account_id INTO STRICT account FROM sales.investors WHERE id=NEW.investor_id;
 END IF;
 IF account IS NOT NULL AND coalesce(NEW.to_account_id,NEW.from_account_id)<>account THEN
  RAISE EXCEPTION 'Wrong investor account' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER investor_account BEFORE INSERT ON sales.cash_operations FOR EACH ROW EXECUTE FUNCTION sales.check_investor_account();
