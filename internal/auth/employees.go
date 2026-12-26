package auth

import (
	"context"
	"database/sql"
	"errors"
	"regexp"

	"github.com/lib/pq"

	"waypay_dedicated/internal/rbac"
)

var (
	ErrDenied      = errors.New("employee access denied")
	ErrUnavailable = errors.New("employee database unavailable")
	validID        = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`).MatchString
)

func (v *Verifier) UseEmployees(db *sql.DB, ownerID string) error {
	if db == nil || !validID(ownerID) {
		return errors.New("AUTH_OWNER_ID must be a platform user UUID")
	}
	v.ownerID, v.db = ownerID, db
	return nil
}

func (v *Verifier) localUser(ctx context.Context, identity claims) (rbac.User, error) {
	user := rbac.User{ID: identity.Subject, Local: true, MembershipID: identity.Membership}
	if user.ID == v.ownerID {
		user.Owner = true
		user.Roles = []string{"owner"}
		return user, nil
	}
	var linked sql.NullString
	err := v.db.QueryRowContext(ctx, `
 SELECT e.platform_user_id::text,e.department,e.position,
 ARRAY(SELECT role_name FROM employee_roles a JOIN roles r ON r.name=a.role_name AND r.active WHERE a.employee_id=e.id ORDER BY role_name),
 ARRAY((SELECT rr.rule_code FROM role_rules rr JOIN employee_roles a USING(role_name)
        JOIN roles r ON r.name=a.role_name AND r.active JOIN rules g ON g.code=rr.rule_code AND g.active WHERE a.employee_id=e.id
        UNION SELECT rule_code FROM employee_rules JOIN rules ON code=rule_code AND active WHERE employee_id=e.id AND effect='allow')
       EXCEPT SELECT rule_code FROM employee_rules WHERE employee_id=e.id AND effect='deny' ORDER BY 1),
 ARRAY(SELECT rule_code FROM employee_rules WHERE employee_id=e.id AND effect='deny')
 FROM employees e WHERE e.id=$1 AND e.active AND (e.platform_user_id IS NULL OR e.platform_user_id=$2)
 `, user.MembershipID, user.ID).Scan(&linked, &user.Department, &user.Position, pq.Array(&user.Roles), pq.Array(&user.Permissions), pq.Array(&user.Denied))
	if errors.Is(err, sql.ErrNoRows) {
		return rbac.User{}, ErrDenied
	}
	if err != nil {
		return rbac.User{}, ErrUnavailable
	}
	if !linked.Valid {
		result, err := v.db.ExecContext(ctx, `UPDATE employees SET platform_user_id=$2 WHERE id=$1 AND active AND (platform_user_id IS NULL OR platform_user_id=$2)`, user.MembershipID, user.ID)
		if err != nil {
			return rbac.User{}, ErrUnavailable
		}
		if n, _ := result.RowsAffected(); n != 1 {
			return rbac.User{}, ErrDenied
		}
	}
	return user, nil
}
