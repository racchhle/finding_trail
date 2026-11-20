//go:build integration

package workspace

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestWorkspaceMigrationsFromEmptySchema(t *testing.T) {
	admin, _ := testServer(t)
	schema := fmt.Sprintf("findingtrail_migration_test_%d", time.Now().UnixNano())
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.DB.Exec(context.Background(), "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.DB.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	t.Setenv("PGOPTIONS", "-c search_path="+schema)
	db, err := Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	var current string
	if err = db.DB.QueryRow(context.Background(), "SELECT current_schema()").Scan(&current); err != nil || current != schema {
		t.Fatal("test did not use its isolated schema")
	}
	var version, columns int
	if err = db.DB.QueryRow(context.Background(), "SELECT max(version) FROM schema_migrations").Scan(&version); err != nil || version != 15 {
		t.Fatal("fresh schema did not reach version 15")
	}
	if err = db.DB.QueryRow(context.Background(), "SELECT count(*) FROM information_schema.columns WHERE table_schema=$1 AND table_name='findings' AND column_name IN ('template_id','source_endpoint')", schema).Scan(&columns); err != nil || columns != 2 {
		t.Fatal("source fields not migrated")
	}
	var workflowColumns int
	if err = db.DB.QueryRow(context.Background(), "SELECT count(*) FROM information_schema.columns WHERE table_schema=$1 AND table_name='findings' AND column_name IN ('workflow_version','retest_criteria','active_retest_id','closed_at')", schema).Scan(&workflowColumns); err != nil || workflowColumns != 4 {
		t.Fatal("workflow fields not migrated")
	}
	var id string
	if err = db.DB.QueryRow(context.Background(), "INSERT INTO projects(name) VALUES('Synthetic migration record') RETURNING id::text").Scan(&id); err != nil {
		t.Fatal(err)
	}
	again, err := Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer again.DB.Close()
	var name string
	if err = again.DB.QueryRow(context.Background(), "SELECT name FROM projects WHERE id=$1", id).Scan(&name); err != nil || name != "Synthetic migration record" {
		t.Fatal("reopening changed existing records")
	}
}
