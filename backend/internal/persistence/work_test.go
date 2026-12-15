package persistence

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestWorkMigrationRollback(t *testing.T) {
	ctx := t.Context()
	dir := filepath.Join(t.TempDir(), "private")
	path, saved := filepath.Join(dir, "current.sqlite"), filepath.Join(dir, "saved.sqlite")
	if err := privateSQLite(path); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(statement string, args ...any) {
		t.Helper()
		if _, err := db.Exec(statement, args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range sqliteMigrations[:4] {
		for _, statement := range m.statements {
			exec(statement)
		}
		exec(`INSERT INTO schema_migrations VALUES(?, '2026-10-01T00:00:00Z')`, m.version)
	}
	const source = `{"id":"rec_old","projectId":"proj_old","type":"project_state","payload":{"state":"active","followUp":"Check build"}}`
	exec(`INSERT INTO entities VALUES('record','rec_old',?,1,'2026-10-01T00:00:00Z')`, source)
	if version, err := Backup(ctx, path, "", saved); err != nil || version != 4 {
		t.Fatalf("snapshot: %d %v", version, err)
	}

	// Fail after creating the new table and the first index. No marker or
	// work object may survive, and the original evidence must stay readable.
	exec(`CREATE INDEX work_replay ON record_changes(record_id)`)
	store := &Store{DB: db, Engine: "sqlite"}
	if err := store.migrate(ctx); err == nil {
		t.Fatal("index collision did not abort migration")
	}
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE name IN ('work_revisions','work_version')`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("partial migration: %d %v", count, err)
	}
	if version, err := validate(ctx, db, "sqlite"); err != nil || version != 4 {
		t.Fatalf("rollback: %d %v", version, err)
	}

	// Rehearse the upgrade on a separate copy of the pre-migration snapshot.
	copyPath := filepath.Join(dir, "restore.sqlite")
	if version, err := Backup(ctx, saved, "", copyPath); err != nil || version != 4 {
		t.Fatalf("restore: %d %v", version, err)
	}
	upgraded, err := Open(ctx, copyPath, "")
	if err != nil {
		t.Fatal(err)
	}
	defer upgraded.Close()
	var record string
	err = upgraded.DB.QueryRow(`SELECT data,(SELECT count(*) FROM work_revisions) FROM entities WHERE kind='record' AND id='rec_old'`).Scan(&record, &count)
	if err != nil || record != source || count != 0 {
		t.Fatalf("historical record changed or created speculative work: %d %v", count, err)
	}
}
