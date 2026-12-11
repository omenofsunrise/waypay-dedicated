package migrator

import (
	"database/sql"
	"slices"
	"strings"
	"testing"

	"waypay_dedicated/sdk"
)

func TestPlanInterleavesModulesAndPreservesHistoryOnRollback(t *testing.T) {
	persons := ModuleMigrations{Module: "persons", Migrations: []sdk.Migration{
		{Version: 2, Name: "link_notes", UpSQL: "SELECT 2", After: []string{"person-notes/1"}},
		{Version: 1, Name: "create_persons", UpSQL: "SELECT 1"},
	}}
	notes := ModuleMigrations{Module: "person-notes", Migrations: []sdk.Migration{
		{Version: 1, Name: "create_notes", UpSQL: "SELECT 3", After: []string{"persons/1"}},
	}}
	audit := ModuleMigrations{Module: "audit", Migrations: []sdk.Migration{
		{Version: 1, Name: "audit_notes", UpSQL: "SELECT 4", After: []string{"persons/2"}},
	}}

	m := New(nil)
	if err := m.RegisterBatch([]ModuleMigrations{persons, notes}); err != nil {
		t.Fatal(err)
	}
	plan, err := m.plan(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"persons/1", "person-notes/1", "persons/2"}
	var ordered []string
	journal := make(map[sdk.MigrationID]sql.NullString)
	for _, task := range plan {
		ordered = append(ordered, task.id.String())
		journal[task.id] = sql.NullString{String: task.checksum, Valid: true}
	}
	if !slices.Equal(ordered, want) {
		t.Fatalf("plan order = %v, want %v", ordered, want)
	}
	if replay, err := m.plan(journal); err != nil || len(replay) != 0 {
		t.Fatalf("plan after restart = %v, %v", replay, err)
	}

	persons.Migrations = persons.Migrations[1:]
	rollback := New(nil)
	if err := rollback.RegisterBatch([]ModuleMigrations{persons, audit}); err != nil {
		t.Fatal(err)
	}
	plan, err = rollback.plan(journal)
	if err != nil || len(plan) != 1 || plan[0].id.String() != "audit/1" || len(journal) != 3 {
		t.Fatalf("plan after rollback = %v, %v, journal size = %d", plan, err, len(journal))
	}
}

func TestPlanRejectsInvalidHistoryAndDependencies(t *testing.T) {
	id := sdk.MigrationID{Module: "notes", Version: 1}
	for _, tc := range []struct {
		name    string
		after   []string
		applied map[sdk.MigrationID]sql.NullString
		want    string
	}{
		{name: "missing dependency", after: []string{"persons/1"}, want: "absent from both"},
		{name: "cycle", after: []string{"audit/1"}, want: "dependency cycle"},
		{name: "changed SQL", applied: map[sdk.MigrationID]sql.NullString{id: {String: strings.Repeat("0", 64), Valid: true}}, want: "checksum mismatch"},
		{name: "unknown legacy", applied: map[sdk.MigrationID]sql.NullString{id: {}}, want: "no trusted checksum"},
		{name: "insert behind history", applied: map[sdk.MigrationID]sql.NullString{{Module: "notes", Version: 2}: {String: strings.Repeat("0", 64), Valid: true}}, want: "before already applied version"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := New(nil)
			batch := []ModuleMigrations{
				{Module: "notes", Migrations: []sdk.Migration{{Version: 1, Name: "notes", UpSQL: "SELECT 1", After: tc.after}}},
				{Module: "audit", Migrations: []sdk.Migration{{Version: 1, Name: "audit", UpSQL: "SELECT 2", After: []string{"notes/1"}}}},
			}
			if err := m.RegisterBatch(batch); err != nil {
				t.Fatal(err)
			}
			if plan, err := m.plan(tc.applied); err == nil || !strings.Contains(err.Error(), tc.want) || plan != nil {
				t.Fatalf("plan = %v, error = %v, want %q", plan, err, tc.want)
			}
		})
	}
}
