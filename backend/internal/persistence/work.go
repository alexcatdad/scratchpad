package persistence

import (
	"context"
	"errors"
	"strings"
)

// Migration 5 is additive. A work item is the latest revision of a stable ID.
// Never turn past project snapshots into tasks or rewrite a capture.
func workStatements(engine string) []string {
	sequence := "INTEGER PRIMARY KEY AUTOINCREMENT"
	if engine == "postgres" {
		sequence = "BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY"
	}
	return []string{
		`CREATE TABLE work_revisions(
 seq ` + sequence + `,
 id TEXT NOT NULL,version INTEGER NOT NULL CHECK(version>0),
 project_kind TEXT NOT NULL DEFAULT 'project' CHECK(project_kind='project'),project_id TEXT NOT NULL,
 title TEXT NOT NULL,status TEXT NOT NULL CHECK(status IN ('todo','active','blocked','done')),owner TEXT NOT NULL,
 progress TEXT NOT NULL,blocker TEXT NOT NULL,next_action TEXT NOT NULL,verification TEXT NOT NULL,
 branch TEXT NOT NULL,agent TEXT NOT NULL,session_id TEXT NOT NULL,
 actor_kind TEXT NOT NULL,credential_fingerprint TEXT NOT NULL,
 created_at TEXT NOT NULL,updated_at TEXT NOT NULL,
 request_id TEXT NOT NULL,request_hash TEXT NOT NULL,
 FOREIGN KEY(project_kind,project_id) REFERENCES entities(kind,id))`,
		`CREATE UNIQUE INDEX work_version ON work_revisions(id,version)`,
		`CREATE UNIQUE INDEX work_replay ON work_revisions(project_id,request_id)`,
		`CREATE INDEX work_project ON work_revisions(project_id,seq)`,
	}
}

var workColumns = []column{
	{"seq", "INTEGER", 0, 1}, {"id", "TEXT", 1, 0}, {"version", "INTEGER", 1, 0},
	{"project_kind", "TEXT", 1, 0}, {"project_id", "TEXT", 1, 0},
	{"title", "TEXT", 1, 0}, {"status", "TEXT", 1, 0}, {"owner", "TEXT", 1, 0},
	{"progress", "TEXT", 1, 0}, {"blocker", "TEXT", 1, 0}, {"next_action", "TEXT", 1, 0}, {"verification", "TEXT", 1, 0},
	{"branch", "TEXT", 1, 0}, {"agent", "TEXT", 1, 0}, {"session_id", "TEXT", 1, 0},
	{"actor_kind", "TEXT", 1, 0}, {"credential_fingerprint", "TEXT", 1, 0},
	{"created_at", "TEXT", 1, 0}, {"updated_at", "TEXT", 1, 0},
	{"request_id", "TEXT", 1, 0}, {"request_hash", "TEXT", 1, 0},
}

func validateWork(ctx context.Context, q queryer, engine string) error {
	if engine == "sqlite" {
		for i, name := range []string{"work_revisions", "work_version", "work_replay", "work_project"} {
			sql, err := scalarText(ctx, q, `SELECT sql FROM sqlite_schema WHERE name=?`, name)
			if err != nil || sql != workStatements(engine)[i] {
				return errors.New("malformed work schema")
			}
		}
		return nil
	}
	for name, suffix := range map[string]string{
		"work_version": "USING btree (id, version)",
		"work_replay":  "USING btree (project_id, request_id)",
		"work_project": "USING btree (project_id, seq)",
	} {
		def, err := scalarText(ctx, q, `SELECT indexdef FROM pg_indexes WHERE schemaname=current_schema() AND tablename='work_revisions' AND indexname=$1`, name)
		if err != nil || !strings.HasSuffix(def, suffix) || strings.HasPrefix(def, "CREATE UNIQUE INDEX") != (name != "work_project") {
			return errors.New("malformed work index")
		}
	}
	return nil
}
