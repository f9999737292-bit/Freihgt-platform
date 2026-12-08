package config

import (
	"strings"
	"testing"
)

func TestDistinctInternalTokensR2(t *testing.T) {
	const ownership = "ownership-gateway-token-r2"
	const pod = "pod-shipment-token-r2"
	const shared = "shared-platform-token-r2"

	t.Run("both-empty", func(t *testing.T) {
		setTokenEnv(t, "", "", "")
		cfg, err := Load()
		if err != nil {
			t.Fatalf("disabled configuration was rejected: %v", err)
		}
		if cfg.PODActionEvidenceShipmentServiceToken != "" {
			t.Fatal("empty pod token was replaced")
		}
	})
	t.Run("whitespace-only", func(t *testing.T) {
		setTokenEnv(t, "  ", " \t ", " ")
		if _, err := Load(); err != nil {
			t.Fatalf("whitespace-only tokens were treated as configured: %v", err)
		}
	})
	t.Run("missing-ownership", func(t *testing.T) {
		setTokenEnv(t, "", pod, "")
		err := mustRejectTokens(t, ownership, pod, shared)
		if !strings.Contains(err.Error(), "must both be set or both be empty") {
			t.Fatal("missing ownership token was not fail-closed")
		}
	})
	t.Run("missing-pod", func(t *testing.T) {
		setTokenEnv(t, ownership, "", "")
		_ = mustRejectTokens(t, ownership, pod, shared)
	})
	t.Run("empty-ownership", func(t *testing.T) {
		setTokenEnv(t, "   ", pod, "")
		_ = mustRejectTokens(t, ownership, pod, shared)
	})
	t.Run("duplicate", func(t *testing.T) {
		setTokenEnv(t, ownership, "  "+ownership+"  ", "")
		err := mustRejectTokens(t, ownership, pod, shared)
		if !strings.Contains(err.Error(), "must be distinct") {
			t.Fatal("duplicate internal tokens were not fail-closed")
		}
	})
	t.Run("shared-platform-collision", func(t *testing.T) {
		setTokenEnv(t, shared, pod, shared)
		err := mustRejectTokens(t, ownership, pod, shared)
		if !strings.Contains(err.Error(), "INTERNAL_SERVICE_TOKEN") {
			t.Fatal("shared platform token collision was not fail-closed")
		}
	})
	t.Run("valid-distinct", func(t *testing.T) {
		setTokenEnv(t, " "+ownership+" ", pod, shared)
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.PODActionEvidenceShipmentServiceToken == "" || cfg.PODActionEvidenceShipmentServiceToken == ownership || cfg.PODActionEvidenceShipmentServiceToken == shared {
			t.Fatal("distinct pod token was not retained")
		}
	})
}

func setTokenEnv(t *testing.T, ownership, pod, shared string) {
	t.Helper()
	t.Setenv("DOCUMENT_OWNERSHIP_GATEWAY_TOKEN", ownership)
	t.Setenv("POD_ACTION_EVIDENCE_SHIPMENT_SERVICE_TOKEN", pod)
	t.Setenv("INTERNAL_SERVICE_TOKEN", shared)
}

func mustRejectTokens(t *testing.T, secrets ...string) error {
	t.Helper()
	_, err := Load()
	if err == nil {
		t.Fatal("invalid internal token configuration was accepted")
	}
	for _, secret := range secrets {
		if secret != "" && strings.Contains(err.Error(), secret) {
			t.Fatal("configuration error included a credential")
		}
	}
	return err
}
