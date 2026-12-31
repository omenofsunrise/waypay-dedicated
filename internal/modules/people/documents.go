package people

import (
	"database/sql"
	"io"
	"mime"
	"net/http"
	"strings"
	"waypay_dedicated/internal/httpapi"
	"waypay_dedicated/internal/rbac"
)

func (m *module) documents(w http.ResponseWriter, r *http.Request) {
	m.query(w, r, `SELECT json_build_object('items',coalesce(json_agg(t ORDER BY archived,created_at DESC),'[]')) FROM (
 SELECT d.*,(SELECT coalesce(json_agg(json_build_object('id',id,'name',filename) ORDER BY filename),'[]') FROM people.files WHERE document_id=d.id) files
 FROM people.documents d WHERE person_id=$1)t`, r.PathValue("id"))
}
func (m *module) archive(w http.ResponseWriter, r *http.Request) {
	var body struct{ Archived *bool }
	if httpapi.DecodeJSON(w, r, &body) != nil || body.Archived == nil {
		httpapi.WriteError(w, 400, "Укажите статус документа")
		return
	}
	m.query(w, r, "UPDATE people.documents SET archived=$2 WHERE id=$1 RETURNING json_build_object('id',id)", r.PathValue("id"), *body.Archived)
}
func (m *module) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 21<<20)
	if r.ParseMultipartForm(5<<20) != nil {
		httpapi.WriteError(w, 400, "Проверьте файлы и размер запроса")
		return
	}
	defer r.MultipartForm.RemoveAll()
	ctx := r.Context()
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		fail(w, err)
		return
	}
	defer tx.Rollback()
	id, ok := insertDocument(w, r, tx, r.PathValue("id"), "")
	if !ok {
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, err)
		return
	}
	httpapi.WriteJSON(w, 201, map[string]string{"id": id})
}

func insertDocument(w http.ResponseWriter, r *http.Request, tx *sql.Tx, personID, prefix string) (string, bool) {
	ctx := r.Context()
	get := func(key string) string { return strings.TrimSpace(r.PostForm.Get(prefix + key)) }
	files := r.MultipartForm.File[prefix+"files"]
	if get("number") == "" && (get("kind") == "Паспорт" || len(files) == 0) {
		httpapi.WriteError(w, 422, "Для паспорта укажите номер, для документа без номера прикрепите файл")
		return "", false
	}
	if get("kind") == "" || !validDate(get("issued_on")) || len(files) > 4 {
		httpapi.WriteError(w, 422, "Проверьте реквизиты. Допустимо до четырёх файлов")
		return "", false
	}
	var id string
	err := tx.QueryRowContext(ctx, `INSERT INTO people.documents(person_id,kind,series,number,issued_on,issuer,author)
 VALUES($1,$2,$3,$4,nullif($5,'')::date,$6,$7) RETURNING id`, personID, get("kind"), get("series"), get("number"), get("issued_on"), get("issuer"), ctx.Value(rbac.UserKey).(rbac.User).ID).Scan(&id)
	if err != nil {
		fail(w, err)
		return "", false
	}
	for _, f := range files {
		if f.Size > 5<<20 {
			httpapi.WriteError(w, 413, "Размер файла превышает 5 МБ")
			return "", false
		}
		reader, e := f.Open()
		if e != nil {
			fail(w, e)
			return "", false
		}
		data, e := io.ReadAll(reader)
		reader.Close()
		if e != nil {
			fail(w, e)
			return "", false
		}
		typ := http.DetectContentType(data)
		if typ != "application/pdf" && typ != "image/jpeg" && typ != "image/png" {
			httpapi.WriteError(w, 422, "Поддерживаются только PDF, JPEG и PNG")
			return "", false
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO people.files(document_id,filename,mime,content) VALUES($1,$2,$3,$4)", id, f.Filename, typ, data); err != nil {
			fail(w, err)
			return "", false
		}
	}
	return id, true
}

func (m *module) download(w http.ResponseWriter, r *http.Request) {
	var data []byte
	var name, typ string
	err := m.db.QueryRowContext(r.Context(), "SELECT filename,mime,content FROM people.files WHERE id=$1", r.PathValue("id")).Scan(&name, &typ, &data)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Write(data)
}
