//go:build integration

package service

import (
	"context"
	"testing"
)

func TestNLOCI021_ServiceHarnessModeC(t *testing.T) {
	t.Setenv("REQUIRE_TEST_DATABASE", "")
	t.Setenv("TEST_DATABASE_URL", "")
	pool := startConsolidationPostgres(t, context.Background())
	var n int
	if err := pool.QueryRow(context.Background(), "select 1").Scan(&n); err != nil || n != 1 {
		t.Fatalf("service mode C: %v n=%d", err, n)
	}
}
