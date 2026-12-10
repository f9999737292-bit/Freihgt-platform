//go:build integration

package repository

import (
	"context"
	"testing"
)

func TestNLOCI020_RepositoryHarnessModeC(t *testing.T) {
	t.Setenv("REQUIRE_TEST_DATABASE", "")
	t.Setenv("TEST_DATABASE_URL", "")
	pool := startPostgres(t, context.Background())
	var n int
	if err := pool.QueryRow(context.Background(), "select 1").Scan(&n); err != nil || n != 1 {
		t.Fatalf("repository mode C: %v n=%d", err, n)
	}
}
