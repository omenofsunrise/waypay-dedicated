CREATE SCHEMA people;
CREATE TABLE people.persons(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 last_name text NOT NULL CHECK(btrim(last_name)<>''),
 first_name text NOT NULL CHECK(btrim(first_name)<>''),
 middle_name text NOT NULL,
 birth_date date,
 registration_address text NOT NULL,
 actual_address text NOT NULL,
 revision bigint NOT NULL DEFAULT 1,
 archived boolean NOT NULL DEFAULT false,
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE people.contacts(
 person_id uuid NOT NULL REFERENCES people.persons,
 kind text NOT NULL CHECK(kind IN ('phone','email')),
 value text NOT NULL CHECK(value<>''),
 is_primary boolean NOT NULL,
 PRIMARY KEY(person_id,kind,value)
);
CREATE UNIQUE INDEX one_phone ON people.contacts(value) WHERE kind='phone';
CREATE UNIQUE INDEX one_primary ON people.contacts(person_id,kind) WHERE is_primary;
CREATE TABLE people.roles(
 person_id uuid REFERENCES people.persons,
 role text CHECK(role IN ('investor','guarantor')),
 PRIMARY KEY(person_id,role)
);
CREATE TABLE people.clients(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 person_id uuid UNIQUE NOT NULL REFERENCES people.persons,
 state text NOT NULL CHECK(state IN ('active','blacklisted','archived')),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE people.staff(
 person_id uuid PRIMARY KEY REFERENCES people.persons,
 employee_id uuid NOT NULL UNIQUE REFERENCES public.employees
);
CREATE TABLE people.documents(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 person_id uuid NOT NULL REFERENCES people.persons,
 kind text NOT NULL CHECK(btrim(kind)<>''),
 series text NOT NULL,
 number text NOT NULL CHECK(btrim(number)<>''),
 issued_on date,
 issuer text NOT NULL,
 author text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 archived boolean NOT NULL DEFAULT false
);
CREATE INDEX documents_person ON people.documents(person_id,created_at);
CREATE UNIQUE INDEX active_document ON people.documents(kind,series,number) WHERE NOT archived;
CREATE TABLE people.files(
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 document_id uuid NOT NULL REFERENCES people.documents,
 filename text NOT NULL,
 mime text NOT NULL CHECK(mime IN ('application/pdf','image/jpeg','image/png')),
 content bytea NOT NULL CHECK(octet_length(content) BETWEEN 1 AND 5242880)
);
CREATE INDEX files_document ON people.files(document_id);
CREATE VIEW people.cards AS SELECT p.*,concat_ws(' ',last_name,first_name,nullif(middle_name,'')) AS full_name,
 c.id client_id, c.state client, s.employee_id,
 ARRAY(SELECT role FROM people.roles WHERE person_id=p.id ORDER BY role) AS roles,
 coalesce((SELECT json_agg(json_build_object('kind',kind,'value',value,'primary',is_primary)
 ORDER BY kind DESC,is_primary DESC,value) FROM people.contacts WHERE person_id=p.id),'[]') AS contacts
 FROM people.persons p LEFT JOIN people.clients c ON c.person_id=p.id LEFT JOIN people.staff s ON s.person_id=p.id;
