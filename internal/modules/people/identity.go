package people

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// Identity creates a person without enrolling them as a client.
type Identity struct {
	Last   string `json:"last_name"`
	First  string `json:"first_name"`
	Middle string `json:"middle_name"`
	Phone  string `json:"phone"`
}

func (p *Identity) Normalize() error {
	c := card{Last: p.Last, First: p.First, Middle: p.Middle, Contacts: []contact{{"phone", p.Phone, true}}}
	if msg := c.validate(); msg != "" {
		return errors.New(msg)
	}
	*p = Identity{c.Last, c.First, c.Middle, c.Contacts[0].Value}
	return nil
}
func (p Identity) Name() string { return strings.TrimSpace(p.Last + " " + p.First + " " + p.Middle) }
func (p Identity) Insert(ctx context.Context, tx *sql.Tx) (string, error) {
	var id string
	err := tx.QueryRowContext(ctx, `INSERT INTO people.persons(last_name,first_name,middle_name,registration_address,actual_address) VALUES($1,$2,$3,'','') RETURNING id`, p.Last, p.First, p.Middle).Scan(&id)
	if err == nil {
		_, err = tx.ExecContext(ctx, "INSERT INTO people.contacts(person_id,kind,value,is_primary) VALUES($1,'phone',$2,true)", id, p.Phone)
	}
	return id, err
}
