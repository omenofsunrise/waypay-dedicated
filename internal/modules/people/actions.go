package people

import (
	"context"
	"database/sql"
	"net/http"

	"waypay_dedicated/internal/httpapi"
)

// Include references from optional modules and extensions. Only the client's
// own row and contact details are removed together with the person.
func clientLinked(ctx context.Context, tx *sql.Tx, person, client string) (bool, error) {
	var query string
	err := tx.QueryRowContext(ctx, `
 SELECT 'SELECT ' || string_agg(format(
   'EXISTS (SELECT FROM %I.%I WHERE %I = %s)',
   n.nspname,t.relname,a.attname,
   CASE WHEN f.confrelid='people.clients'::regclass THEN 'ids.client' ELSE 'ids.person' END
 ), ' OR ') || ' FROM (VALUES ($1::uuid,$2::uuid)) ids(person,client)'
 FROM pg_constraint f
 JOIN pg_class t ON t.oid=f.conrelid
 JOIN pg_namespace n ON n.oid=t.relnamespace
 JOIN pg_attribute a ON a.attrelid=t.oid AND a.attnum=f.conkey[1]
 WHERE f.contype='f' AND f.confrelid IN ('people.clients'::regclass,'people.persons'::regclass)
 AND f.conrelid NOT IN ('people.contacts'::regclass,'people.clients'::regclass)
 `).Scan(&query)
	if err != nil {
		return false, err
	}
	var linked bool
	err = tx.QueryRowContext(ctx, query, person, client).Scan(&linked)
	return linked, err
}

func (m *module) clientActions(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Action   string
		Revision int64
	}
	write := r.Method == "POST"
	if write && httpapi.DecodeJSON(w, r, &in) != nil {
		httpapi.WriteError(w, 400, "Некорректное действие")
		return
	}
	ctx := r.Context()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	id := r.PathValue("id")
	var client, state string
	var rev int64
	var archived bool
	q := "SELECT c.id,c.state,p.revision,p.archived FROM people.persons p JOIN people.clients c ON c.person_id=p.id WHERE p.id=$1"
	if write {
		q += " FOR UPDATE OF p,c"
	}
	if err = tx.QueryRowContext(ctx, q, id).Scan(&client, &state, &rev, &archived); err != nil {
		fail(w, err)
		return
	}
	if !write || in.Action == "delete" {
		linked, err := clientLinked(ctx, tx, id, client)
		if err != nil {
			fail(w, err)
			return
		}
		if !write {
			httpapi.WriteJSON(w, 200, map[string]bool{"can_delete": !linked})
			return
		}
		if linked {
			httpapi.WriteError(w, 409, "У клиента есть связанные записи. Переместите его в архив.")
			return
		}
	}
	if rev != in.Revision {
		httpapi.WriteError(w, 409, "Карточка изменилась. Обновите страницу.")
		return
	}
	if in.Action == "delete" {
		for _, q := range []string{"DELETE FROM people.contacts WHERE person_id=$1", "DELETE FROM people.clients WHERE person_id=$1", "DELETE FROM people.persons WHERE id=$1"} {
			if _, err = tx.ExecContext(ctx, q, id); err != nil {
				fail(w, err)
				return
			}
		}
	} else {
		switch in.Action {
		case "blacklist", "unblacklist":
			if archived || state == "archived" {
				httpapi.WriteError(w, 409, "Сначала восстановите клиента из архива")
				return
			}
			state = "active"
			if in.Action == "blacklist" {
				state = "blacklisted"
			}
		case "restore":
			if !archived && state != "archived" {
				httpapi.WriteError(w, 409, "Клиент уже вне архива")
				return
			}
			archived = false
			if state == "archived" {
				state = "active"
			}
		case "archive":
			state = "archived"
		default:
			httpapi.WriteError(w, 400, "Неизвестное действие")
			return
		}
		if _, err = tx.ExecContext(ctx, "UPDATE people.clients SET state=$2 WHERE id=$1", client, state); err != nil {
			fail(w, err)
			return
		}
		if _, err = tx.ExecContext(ctx, "UPDATE people.persons SET archived=$2,revision=revision+1,updated_at=now() WHERE id=$1", id, archived); err != nil {
			fail(w, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
