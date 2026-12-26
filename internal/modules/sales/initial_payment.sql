ALTER TABLE sales.payments ADD COLUMN is_initial boolean NOT NULL DEFAULT false;
CREATE UNIQUE INDEX one_initial_payment ON sales.payments(contract_id) WHERE is_initial;
