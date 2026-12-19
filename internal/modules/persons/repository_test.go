package persons

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

func TestCreatePerson(t *testing.T) {
	raw := os.Getenv("WAYPAY_TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("requires WAYPAY_TEST_DATABASE_URL")
	}
	cfg, err := pgx.ParseConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	admin := stdlib.OpenDB(*cfg.Copy())
	defer admin.Close()
	namespace := fmt.Sprintf("people_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec("CREATE SCHEMA " + namespace); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec("DROP SCHEMA " + namespace + " CASCADE")
	cfg.RuntimeParams["search_path"] = namespace
	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	if _, err := db.Exec(migrations()[0].UpSQL); err != nil {
		t.Fatal(err)
	}
	birth, reg, addr := "1997-04-20", "A", "B"
	p, err := NewRepo(db, nil).Create(t.Context(), CreateInput{FullName: "Example", BirthDate: &birth, RegistrationAddress: &reg, FactAddress: &addr})
	if err != nil {
		t.Fatal(err)
	}
	if p.ID == "" || p.BirthDate == nil || *p.BirthDate != birth || p.RegistrationAddress == nil || *p.RegistrationAddress != reg || p.FactAddress == nil || *p.FactAddress != addr {
		t.Fatal("incorrect person fields")
	}
}
