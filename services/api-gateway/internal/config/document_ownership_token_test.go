package config

import (
	"strings"
	"testing"

	"github.com/freight-platform/shared-go/writeauthority"
)

func TestR1_010_MatchingInternalCredentialsRejected(t *testing.T) {
	pem := mustGatewayPEM(t)
	baseEnv(t, pem)
	t.Setenv("WRITE_AUTHORITY_ENABLED", "true")
	t.Setenv("DOCUMENT_OWNERSHIP_GATEWAY_TOKEN", "shared-platform-secret")
	t.Setenv("INTERNAL_SERVICE_TOKEN", "shared-platform-secret")
	_, err := Load()
	if err == nil {
		t.Fatal("R1-010 expected rejection of shared ownership/internal token")
	}
	if strings.Contains(err.Error(), "shared-platform-secret") {
		t.Fatal("R1-014 token exposure in error")
	}
}

func TestR1_011_DistinctCredentialsAccepted(t *testing.T) {
	pem := mustGatewayPEM(t)
	baseEnv(t, pem)
	t.Setenv("WRITE_AUTHORITY_ENABLED", "true")
	t.Setenv("DOCUMENT_OWNERSHIP_GATEWAY_TOKEN", "dedicated-ownership-token")
	t.Setenv("INTERNAL_SERVICE_TOKEN", "shared-platform-secret")
	t.Setenv("TRACKING_INTERNAL_SERVICE_TOKEN", "tracking-token")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DocumentOwnershipGatewayToken != "dedicated-ownership-token" {
		t.Fatal("expected dedicated token retained")
	}
}

func TestR1_012_DisabledRuntimeWithoutOwnershipTokenPreserved(t *testing.T) {
	t.Setenv("ENVIRONMENT", "test")
	t.Setenv("INTEGRATION_AUTH_ENABLED", "false")
	t.Setenv("INTERNAL_SERVICE_TOKEN", "shared-platform-secret")
	t.Setenv("ANALYTICS_GATEWAY_CALLER_TOKEN", "analytics-caller-secret")
	t.Setenv("WRITE_AUTHORITY_ENABLED", "false")
	t.Setenv("DOCUMENT_OWNERSHIP_GATEWAY_TOKEN", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.WriteAuthorityEnabled || cfg.DocumentOwnershipGatewayToken != "" {
		t.Fatal("disabled runtime must keep empty ownership token safe")
	}
}

func TestR1_013_EnabledRuntimeWithoutRequiredTokenFailsClosed(t *testing.T) {
	pem := mustGatewayPEM(t)
	baseEnv(t, pem)
	t.Setenv("WRITE_AUTHORITY_ENABLED", "true")
	t.Setenv("DOCUMENT_OWNERSHIP_GATEWAY_TOKEN", "")
	_, err := Load()
	if err == nil {
		t.Fatal("R1-013 expected fail closed without ownership token")
	}
	if !strings.Contains(err.Error(), "DOCUMENT_OWNERSHIP_GATEWAY_TOKEN") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestR1_014_NoTokenExposureInErrors(t *testing.T) {
	secret := "super-secret-ownership-value"
	err := validateDocumentOwnershipTokenDistinct(Config{
		DocumentOwnershipGatewayToken: secret,
		InternalServiceToken:          secret,
	})
	if err == nil {
		t.Fatal("expected distinctness error")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatal("error disclosed ownership token value")
	}
}

func TestValidateDocumentOwnershipTokenDistinctTracking(t *testing.T) {
	err := validateDocumentOwnershipTokenDistinct(Config{
		DocumentOwnershipGatewayToken: "same",
		TrackingInternalToken:         "same",
		InternalServiceToken:          "other",
		AnalyticsGatewayCallerToken:   "analytics",
	})
	if err == nil || !strings.Contains(err.Error(), "TRACKING_INTERNAL_SERVICE_TOKEN") {
		t.Fatalf("expected tracking collision, got %v", err)
	}
}

func baseEnv(t *testing.T, pem string) {
	t.Helper()
	t.Setenv("ENVIRONMENT", "test")
	t.Setenv("INTEGRATION_AUTH_ENABLED", "false")
	t.Setenv("INTERNAL_SERVICE_TOKEN", "shared-platform-secret")
	t.Setenv("ANALYTICS_GATEWAY_CALLER_TOKEN", "analytics-caller-secret")
	t.Setenv("TRACKING_INTERNAL_SERVICE_TOKEN", "tracking-token")
	t.Setenv("WRITE_AUTHORITY_GATEWAY_KID", "gw-test")
	t.Setenv("WRITE_AUTHORITY_GATEWAY_PRIVATE_KEY_PEM", pem)
}

func mustGatewayPEM(t *testing.T) string {
	t.Helper()
	_, priv, err := writeauthority.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	pem, err := writeauthority.MarshalPrivatePEM(priv)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem)
}
