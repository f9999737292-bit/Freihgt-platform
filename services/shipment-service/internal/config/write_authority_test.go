package config

import (
	"strings"
	"testing"

	"github.com/freight-platform/shared-go/writeauthority"
)

func TestLoadRejectsSigningKeyWithoutDisclosure(t *testing.T) {
	t.Setenv("ENVIRONMENT", "test")
	t.Setenv("INTERNAL_SERVICE_TOKEN", "shared-platform-secret")
	t.Setenv("ANALYTICS_SOURCE_CALLER_TOKEN", "analytics-source-secret")
	secret := "SUPER-SECRET-KEY-MATERIAL"
	t.Setenv("SHIPMENT_WRITE_AUTHORITY_SIGNING_KID", "")
	t.Setenv("SHIPMENT_WRITE_AUTHORITY_SIGNING_KEY_PEM", secret)
	_, err := Load()
	if err == nil || strings.Contains(err.Error(), secret) {
		t.Fatal("invalid signing key was accepted or disclosed")
	}
}

func TestLoadAcceptsDedicatedShipmentKey(t *testing.T) {
	t.Setenv("ENVIRONMENT", "test")
	t.Setenv("INTERNAL_SERVICE_TOKEN", "shared-platform-secret")
	t.Setenv("ANALYTICS_SOURCE_CALLER_TOKEN", "analytics-source-secret")
	_, private, err := writeauthority.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	pemBytes, err := writeauthority.MarshalPrivatePEM(private)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHIPMENT_WRITE_AUTHORITY_SIGNING_KID", "shipment-pod-v1")
	t.Setenv("SHIPMENT_WRITE_AUTHORITY_SIGNING_KEY_PEM", string(pemBytes))
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.WriteAuthoritySigningKID != "shipment-pod-v1" || !strings.Contains(cfg.WriteAuthoritySigningKeyPEM, "PRIVATE KEY") {
		t.Fatal("dedicated shipment signing key was not loaded")
	}
	if cfg.PODProtectedFlowEnabled {
		t.Fatal("protected flow must stay disabled unless SHIPMENT_POD_PROTECTED_FLOW_ENABLED is set")
	}
}

func TestC1R1ProtectedFlowDefaultsOff(t *testing.T) {
	t.Setenv("ENVIRONMENT", "test")
	t.Setenv("INTERNAL_SERVICE_TOKEN", "shared-platform-secret")
	t.Setenv("ANALYTICS_SOURCE_CALLER_TOKEN", "analytics-source-secret")
	t.Setenv("SHIPMENT_POD_PROTECTED_FLOW_ENABLED", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PODProtectedFlowEnabled {
		t.Fatal("empty flag enabled the protected flow")
	}
	t.Setenv("SHIPMENT_POD_PROTECTED_FLOW_ENABLED", "true")
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.PODProtectedFlowEnabled {
		t.Fatal("true did not enable the protected flow")
	}
}
