//go:build integration

package transportexecution

import (
	"path/filepath"
	"sort"
	"testing"
)

func TestC1R1PODLifecycleA2CMigration000108(t *testing.T) {
	env := startPostgres(t)
	dir, err := locateMigrations()
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.up.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	for _, file := range files {
		base := filepath.Base(file)
		num := migrationNumber(base)
		if num <= 90 || num > 108 {
			continue
		}
		if err := execSQLFile(env.ctx, env.pool, file); err != nil {
			t.Fatalf("up %s: %v", base, err)
		}
	}
	assertEvidenceFunction(t, env, true)
	down := filepath.Join(dir, "000108_pod_completed_delivery_evidence_authority.down.sql")
	if err := execSQLFile(env.ctx, env.pool, down); err != nil {
		t.Fatal(err)
	}
	assertEvidenceFunction(t, env, false)
	up := filepath.Join(dir, "000108_pod_completed_delivery_evidence_authority.up.sql")
	if err := execSQLFile(env.ctx, env.pool, up); err != nil {
		t.Fatal(err)
	}
	assertEvidenceFunction(t, env, true)
}

func assertEvidenceFunction(t *testing.T, env *execEnv, present bool) {
	t.Helper()
	var exists bool
	if err := env.pool.QueryRow(env.ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM pg_catalog.pg_proc AS proc
			JOIN pg_catalog.pg_namespace AS namespace ON namespace.oid = proc.pronamespace
			WHERE namespace.nspname = 'transport'
			  AND proc.proname = 'pod_completed_delivery_evidence_exists'
		)
	`).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists != present {
		t.Fatalf("function present=%v want %v", exists, present)
	}
	if !present {
		return
	}
	var definer bool
	var owner string
	var runtimeExecute bool
	var publicExecute bool
	var runtimeSelect bool
	if err := env.pool.QueryRow(env.ctx, `
		SELECT proc.prosecdef,
		       pg_catalog.pg_get_userbyid(proc.proowner),
		       pg_catalog.has_function_privilege('shipment_runtime', proc.oid, 'EXECUTE'),
		       pg_catalog.has_function_privilege('public', proc.oid, 'EXECUTE'),
		       pg_catalog.has_table_privilege('shipment_runtime', 'documents.pod_delivery_action_evidence', 'SELECT')
		FROM pg_catalog.pg_proc AS proc
		JOIN pg_catalog.pg_namespace AS namespace ON namespace.oid = proc.pronamespace
		WHERE namespace.nspname = 'transport'
		  AND proc.proname = 'pod_completed_delivery_evidence_exists'
	`).Scan(&definer, &owner, &runtimeExecute, &publicExecute, &runtimeSelect); err != nil {
		t.Fatal(err)
	}
	if !definer || owner == "shipment_runtime" || !runtimeExecute || publicExecute || runtimeSelect {
		t.Fatalf("definer=%v owner=%s runtime_execute=%v public_execute=%v runtime_select=%v", definer, owner, runtimeExecute, publicExecute, runtimeSelect)
	}
}
