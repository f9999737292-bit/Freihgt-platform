package config

import "testing"

func TestPODProtectedFlowDefaultsOff(t *testing.T) {
	t.Setenv("BILLING_POD_PROTECTED_FLOW_ENABLED", "")
	t.Setenv("DATABASE_URL", "postgres://freight:freight@localhost:5432/freight_platform?sslmode=disable")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PODProtectedFlowEnabled {
		t.Fatal("POD protected flow must default off")
	}
}

func TestPODProtectedFlowFlagParsesTrue(t *testing.T) {
	t.Setenv("BILLING_POD_PROTECTED_FLOW_ENABLED", "true")
	t.Setenv("DATABASE_URL", "postgres://freight:freight@localhost:5432/freight_platform?sslmode=disable")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.PODProtectedFlowEnabled {
		t.Fatal("explicit true must enable the fail-closed gate")
	}
}
