ALTER TABLE public.employees ADD COLUMN person_id uuid UNIQUE REFERENCES people.persons(id);
UPDATE public.employees e SET person_id=s.person_id FROM people.staff s WHERE s.employee_id=e.id;
ALTER TABLE people.roles RENAME TO person_roles;

CREATE OR REPLACE VIEW people.cards AS
 SELECT p.*,concat_ws(' ',last_name,first_name,nullif(middle_name,'')) AS full_name,
 c.id client_id, c.state client, e.id employee_id,
 ARRAY(SELECT role FROM people.person_roles WHERE person_id=p.id ORDER BY role) AS roles,
 coalesce((SELECT json_agg(json_build_object('kind',kind,'value',value,'primary',is_primary)
 ORDER BY kind DESC,is_primary DESC,value) FROM people.contacts WHERE person_id=p.id),'[]') AS contacts
 FROM people.persons p LEFT JOIN people.clients c ON c.person_id=p.id
 LEFT JOIN public.employees e ON e.person_id=p.id;

DROP TABLE people.staff;
COMMENT ON TABLE people.person_roles IS 'Роли в сделках. Не предоставляют доступ к системе.';
COMMENT ON COLUMN public.employees.person_id IS 'Необязательная связь учётной записи с карточкой человека.';
