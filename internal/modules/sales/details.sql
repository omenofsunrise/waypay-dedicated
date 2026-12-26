ALTER TABLE sales.payments
 ADD COLUMN method text NOT NULL DEFAULT '' CHECK(method IN ('','cash','card','transfer','other')),
 ADD COLUMN note text NOT NULL DEFAULT '' CHECK(length(note)<=1000);

CREATE TABLE sales.schedule_notes (
 contract_id uuid NOT NULL,
 num int NOT NULL,
 note text NOT NULL CHECK(length(note)<=1000),
 author text NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(contract_id,num),
 FOREIGN KEY(contract_id,num) REFERENCES sales.schedule(contract_id,num)
);
