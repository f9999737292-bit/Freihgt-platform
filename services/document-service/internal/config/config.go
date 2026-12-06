package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	ServiceName                           string
	Environment                           string
	HTTPPort                              int
	LogLevel                              string
	DatabaseURL                           string
	StorageRoot                           string
	PODActionEvidenceShipmentServiceToken string
}

func Load() (Config, error) {
	portRaw := os.Getenv("DOCUMENT_SERVICE_PORT")
	if portRaw == "" {
		portRaw = os.Getenv("HTTP_PORT")
	}
	if portRaw == "" {
		portRaw = "8086"
	}

	port, err := strconv.Atoi(portRaw)
	if err != nil {
		return Config{}, fmt.Errorf("invalid DOCUMENT_SERVICE_PORT: %w", err)
	}

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://freight:freight_password@localhost:5432/freight_platform?sslmode=disable"
	}
	ownershipToken := strings.TrimSpace(os.Getenv("DOCUMENT_OWNERSHIP_GATEWAY_TOKEN"))
	podToken := strings.TrimSpace(os.Getenv("POD_ACTION_EVIDENCE_SHIPMENT_SERVICE_TOKEN"))
	sharedToken := strings.TrimSpace(os.Getenv("INTERNAL_SERVICE_TOKEN"))
	if err := validateDistinctInternalTokens(ownershipToken, podToken, sharedToken); err != nil {
		return Config{}, err
	}

	return Config{
		ServiceName:                           "document-service",
		Environment:                           getEnv("ENVIRONMENT", "development"),
		HTTPPort:                              port,
		LogLevel:                              getEnv("LOG_LEVEL", "info"),
		DatabaseURL:                           databaseURL,
		StorageRoot:                           getEnv("DOCUMENT_STORAGE_ROOT", "./data/document-storage"),
		PODActionEvidenceShipmentServiceToken: podToken,
	}, nil
}

// validateDistinctInternalTokens rejects a partial or colliding internal-route
// configuration. Both tokens empty keeps the current request-time deny path.
// The error text never includes credential values, and no fallback credential is substituted.
func validateDistinctInternalTokens(ownershipToken, podToken, sharedToken string) error {
	if ownershipToken == "" && podToken == "" {
		return nil
	}
	if ownershipToken == "" || podToken == "" {
		return fmt.Errorf("DOCUMENT_OWNERSHIP_GATEWAY_TOKEN and POD_ACTION_EVIDENCE_SHIPMENT_SERVICE_TOKEN must both be set or both be empty")
	}
	if ownershipToken == podToken {
		return fmt.Errorf("DOCUMENT_OWNERSHIP_GATEWAY_TOKEN and POD_ACTION_EVIDENCE_SHIPMENT_SERVICE_TOKEN must be distinct")
	}
	if sharedToken != "" && (ownershipToken == sharedToken || podToken == sharedToken) {
		return fmt.Errorf("DOCUMENT_OWNERSHIP_GATEWAY_TOKEN and POD_ACTION_EVIDENCE_SHIPMENT_SERVICE_TOKEN must be distinct from INTERNAL_SERVICE_TOKEN")
	}
	return nil
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
