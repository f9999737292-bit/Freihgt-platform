package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/freight-platform/shipment-service/internal/podauthority"
	"github.com/google/uuid"
)

type Config struct {
	ServiceName                          string
	Environment                          string
	HTTPPort                             int
	HTTPListenHost                       string
	LogLevel                             string
	DatabaseURL                          string
	Outbox                               OutboxConfig
	InternalServiceToken                 string
	AnalyticsSourceCallerToken           string
	JWTSecret                            string
	CompanyRelationshipBaseURL           string
	ShipmentRelationshipServiceToken     string
	CompanyRelationshipRevalidationToken string
	RelationshipActivationEnabled        bool
	WriteAuthoritySigningKID             string
	WriteAuthoritySigningKeyPEM          string
	PODProtectedFlowEnabled              bool
	Notification                         NotificationConfig
	FCM                                  FCMConfig
}

type NotificationConfig struct {
	Enabled      bool
	WorkerID     string
	PollInterval time.Duration
	BatchSize    int
	LeaseTimeout time.Duration
	MaxAttempts  int
	RetryBackoff time.Duration
}

type FCMConfig struct {
	ProjectID   string
	AccessToken string
}

type OutboxConfig struct {
	Enabled        bool
	Transport      string
	PollInterval   time.Duration
	BatchSize      int
	PublishTimeout time.Duration
	LeaseTimeout   time.Duration
	MaxAttempts    int
	WorkerID       string
	Kafka          KafkaConfig
}

func Load() (Config, error) {
	portRaw := os.Getenv("SHIPMENT_SERVICE_PORT")
	if portRaw == "" {
		portRaw = os.Getenv("HTTP_PORT")
	}
	if portRaw == "" {
		portRaw = "8085"
	}

	port, err := strconv.Atoi(portRaw)
	if err != nil {
		return Config{}, fmt.Errorf("invalid SHIPMENT_SERVICE_PORT: %w", err)
	}

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://freight:freight_password@localhost:5432/freight_platform?sslmode=disable"
	}

	outbox, err := loadOutboxConfig()
	if err != nil {
		return Config{}, err
	}
	notification, err := loadNotificationConfig()
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		ServiceName:                          "shipment-service",
		Environment:                          getEnv("ENVIRONMENT", "development"),
		HTTPPort:                             port,
		HTTPListenHost:                       strings.TrimSpace(os.Getenv("SHIPMENT_HTTP_LISTEN_HOST")),
		LogLevel:                             getEnv("LOG_LEVEL", "info"),
		DatabaseURL:                          databaseURL,
		Outbox:                               outbox,
		InternalServiceToken:                 strings.TrimSpace(os.Getenv("INTERNAL_SERVICE_TOKEN")),
		AnalyticsSourceCallerToken:           strings.TrimSpace(os.Getenv("ANALYTICS_SOURCE_CALLER_TOKEN")),
		JWTSecret:                            strings.TrimSpace(os.Getenv("JWT_SECRET")),
		CompanyRelationshipBaseURL:           strings.TrimRight(strings.TrimSpace(os.Getenv("COMPANY_RELATIONSHIP_BASE_URL")), "/"),
		ShipmentRelationshipServiceToken:     strings.TrimSpace(os.Getenv("SHIPMENT_RELATIONSHIP_SERVICE_TOKEN")),
		CompanyRelationshipRevalidationToken: strings.TrimSpace(os.Getenv("COMPANY_RELATIONSHIP_REVALIDATION_TOKEN")),
		RelationshipActivationEnabled:        parseBool(getEnv("TMS_RELATIONSHIP_ACTIVATION_ENABLED", "false")),
		WriteAuthoritySigningKID:             strings.TrimSpace(os.Getenv("SHIPMENT_WRITE_AUTHORITY_SIGNING_KID")),
		WriteAuthoritySigningKeyPEM:          os.Getenv("SHIPMENT_WRITE_AUTHORITY_SIGNING_KEY_PEM"),
		PODProtectedFlowEnabled:              parseBool(os.Getenv("SHIPMENT_POD_PROTECTED_FLOW_ENABLED")),
		Notification:                         notification,
		FCM: FCMConfig{
			ProjectID:   strings.TrimSpace(os.Getenv("FCM_PROJECT_ID")),
			AccessToken: strings.TrimSpace(os.Getenv("FCM_ACCESS_TOKEN")),
		},
	}
	if _, err := HTTPListenAddr(cfg.HTTPListenHost, cfg.HTTPPort); err != nil {
		return Config{}, err
	}
	if cfg.AnalyticsSourceCallerToken == "" || cfg.AnalyticsSourceCallerToken == cfg.InternalServiceToken {
		return Config{}, fmt.Errorf("ANALYTICS_SOURCE_CALLER_TOKEN must be set and distinct from INTERNAL_SERVICE_TOKEN")
	}
	if _, err := podauthority.NewIssuerFromPEM(cfg.WriteAuthoritySigningKID, cfg.WriteAuthoritySigningKeyPEM); err != nil {
		return Config{}, fmt.Errorf("SHIPMENT_WRITE_AUTHORITY_SIGNING_KEY_PEM is invalid")
	}
	return cfg, nil
}

// HTTPListenAddr keeps the historical all-interface bind when host is empty.
// The isolated stand sets the host to 127.0.0.1. Any other host is rejected.
func HTTPListenAddr(host string, port int) (string, error) {
	if port <= 0 || port > 65535 {
		return "", fmt.Errorf("http port must be between 1 and 65535")
	}
	host = strings.TrimSpace(host)
	if host == "" {
		return fmt.Sprintf(":%d", port), nil
	}
	if host != "127.0.0.1" {
		return "", fmt.Errorf("http listen host %q is not allowed", host)
	}
	return fmt.Sprintf("127.0.0.1:%d", port), nil
}

func loadNotificationConfig() (NotificationConfig, error) {
	pollInterval, err := parseDuration(getEnv("DRIVER_NOTIFICATION_POLL_INTERVAL", "2s"))
	if err != nil {
		return NotificationConfig{}, err
	}
	leaseTimeout, err := parseDuration(getEnv("DRIVER_NOTIFICATION_LEASE_TIMEOUT", "30s"))
	if err != nil {
		return NotificationConfig{}, err
	}
	retryBackoff, err := parseDuration(getEnv("DRIVER_NOTIFICATION_RETRY_BACKOFF", "5s"))
	if err != nil {
		return NotificationConfig{}, err
	}
	batchSize, _ := strconv.Atoi(getEnv("DRIVER_NOTIFICATION_BATCH_SIZE", "10"))
	maxAttempts, _ := strconv.Atoi(getEnv("DRIVER_NOTIFICATION_MAX_ATTEMPTS", "3"))
	workerID := strings.TrimSpace(os.Getenv("DRIVER_NOTIFICATION_WORKER_ID"))
	if workerID == "" {
		workerID = "driver-notification-" + uuid.NewString()
	}
	return NotificationConfig{
		Enabled:      parseBool(getEnv("DRIVER_NOTIFICATION_ENABLED", "true")),
		WorkerID:     workerID,
		PollInterval: pollInterval,
		BatchSize:    batchSize,
		LeaseTimeout: leaseTimeout,
		MaxAttempts:  maxAttempts,
		RetryBackoff: retryBackoff,
	}, nil
}

func loadOutboxConfig() (OutboxConfig, error) {
	enabled := parseBool(getEnv("SHIPMENT_OUTBOX_ENABLED", "false"))
	pollInterval, err := parseDuration(getEnv("SHIPMENT_OUTBOX_POLL_INTERVAL", "2s"))
	if err != nil {
		return OutboxConfig{}, fmt.Errorf("invalid SHIPMENT_OUTBOX_POLL_INTERVAL: %w", err)
	}
	batchSize, err := strconv.Atoi(getEnv("SHIPMENT_OUTBOX_BATCH_SIZE", "50"))
	if err != nil {
		return OutboxConfig{}, fmt.Errorf("invalid SHIPMENT_OUTBOX_BATCH_SIZE: %w", err)
	}
	publishTimeout, err := parseDuration(getEnv("SHIPMENT_OUTBOX_PUBLISH_TIMEOUT", "10s"))
	if err != nil {
		return OutboxConfig{}, fmt.Errorf("invalid SHIPMENT_OUTBOX_PUBLISH_TIMEOUT: %w", err)
	}
	leaseTimeout, err := parseDuration(getEnv("SHIPMENT_OUTBOX_LEASE_TIMEOUT", "60s"))
	if err != nil {
		return OutboxConfig{}, fmt.Errorf("invalid SHIPMENT_OUTBOX_LEASE_TIMEOUT: %w", err)
	}
	maxAttempts, err := strconv.Atoi(getEnv("SHIPMENT_OUTBOX_MAX_ATTEMPTS", "5"))
	if err != nil {
		return OutboxConfig{}, fmt.Errorf("invalid SHIPMENT_OUTBOX_MAX_ATTEMPTS: %w", err)
	}
	workerID := strings.TrimSpace(os.Getenv("SHIPMENT_OUTBOX_WORKER_ID"))
	if workerID == "" {
		host, _ := os.Hostname()
		if host == "" {
			host = "shipment-service"
		}
		workerID = host + "-" + uuid.NewString()
	}

	kafka, err := loadKafkaConfig()
	if err != nil {
		return OutboxConfig{}, err
	}

	cfg := OutboxConfig{
		Enabled:        enabled,
		Transport:      strings.TrimSpace(os.Getenv("SHIPMENT_OUTBOX_TRANSPORT")),
		PollInterval:   pollInterval,
		BatchSize:      batchSize,
		PublishTimeout: publishTimeout,
		LeaseTimeout:   leaseTimeout,
		MaxAttempts:    maxAttempts,
		WorkerID:       workerID,
		Kafka:          kafka,
	}
	if err := cfg.Validate(); err != nil {
		return OutboxConfig{}, err
	}
	return cfg, nil
}

func (c OutboxConfig) Validate() error {
	if c.BatchSize <= 0 {
		return fmt.Errorf("SHIPMENT_OUTBOX_BATCH_SIZE must be > 0")
	}
	if c.MaxAttempts <= 0 {
		return fmt.Errorf("SHIPMENT_OUTBOX_MAX_ATTEMPTS must be > 0")
	}
	if c.PublishTimeout <= 0 {
		return fmt.Errorf("SHIPMENT_OUTBOX_PUBLISH_TIMEOUT must be > 0")
	}
	if c.LeaseTimeout <= c.PublishTimeout {
		return fmt.Errorf("SHIPMENT_OUTBOX_LEASE_TIMEOUT must be greater than SHIPMENT_OUTBOX_PUBLISH_TIMEOUT")
	}
	if c.PollInterval <= 0 {
		return fmt.Errorf("SHIPMENT_OUTBOX_POLL_INTERVAL must be > 0")
	}
	if strings.TrimSpace(c.WorkerID) == "" {
		return fmt.Errorf("SHIPMENT_OUTBOX_WORKER_ID must not be empty")
	}
	if c.Enabled && strings.TrimSpace(c.Transport) == "" {
		return fmt.Errorf("SHIPMENT_OUTBOX_ENABLED=true requires SHIPMENT_OUTBOX_TRANSPORT")
	}
	if c.Enabled && strings.EqualFold(strings.TrimSpace(c.Transport), "kafka") {
		if err := c.Kafka.ValidateRequired(); err != nil {
			return err
		}
	}
	return nil
}

func parseBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func parseDuration(raw string) (time.Duration, error) {
	return time.ParseDuration(strings.TrimSpace(raw))
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
