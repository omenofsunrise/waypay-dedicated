ALTER TABLE access_roles RENAME TO roles;
ALTER TABLE roles ADD COLUMN source text NOT NULL DEFAULT 'local',
 ADD COLUMN active boolean NOT NULL DEFAULT true;
UPDATE roles SET source='system' WHERE name='admin';
INSERT INTO roles(name,source) VALUES('owner','system'),('worker','system');
ALTER TABLE employee_roles ADD CONSTRAINT owner_from_platform CHECK(role_name <> 'owner');

CREATE TABLE rules(
 code text PRIMARY KEY,
 title text NOT NULL,
 source text NOT NULL,
 active boolean NOT NULL DEFAULT true
);
INSERT INTO rules SELECT DISTINCT permission,permission,'core',true FROM permissions;
CREATE TABLE role_rules(
 role_name text REFERENCES roles(name) ON DELETE CASCADE,
 rule_code text REFERENCES rules(code) CHECK(rule_code NOT IN ('employees.manage','extensions.manage')),
 PRIMARY KEY(role_name,rule_code)
);
CREATE TABLE employee_rules(
 employee_id uuid REFERENCES employees,
 rule_code text REFERENCES rules(code) CHECK(rule_code NOT IN ('employees.manage','extensions.manage')),
 effect text NOT NULL CHECK(effect IN ('allow','deny')),
 added_by text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(employee_id,rule_code)
);
INSERT INTO role_rules SELECT role_name,permission FROM permissions WHERE role_name IS NOT NULL;
INSERT INTO employee_rules SELECT employee_id,permission,effect,added_by,created_at FROM permissions WHERE employee_id IS NOT NULL;
DROP TABLE permissions;
