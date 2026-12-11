// Package securityacceptance creates a uniquely owned temporary database
// for mandatory document-security PostgreSQL tests.
//
// The helper accepts only an external loopback PostgreSQL URL. It never
// searches for or starts an embedded PostgreSQL binary. Each mandatory
// parent must use the cluster assigned to it.
package securityacceptance

import (
	"context"
	"errors"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var (
	ownedNamePattern    = regexp.MustCompile(`^dwb_[0-9a-f]{12}$`)
	databaseNamePattern = regexp.MustCompile(`^[a-z0-9_]+$`)
)

// OwnedDatabase is one temporary database created for a single test.
type OwnedDatabase struct {
	URL      string
	Cluster  string
	Endpoint string
	cleanup  func(context.Context) error
}

// Cleanup drops only the database created for this test.
func (o OwnedDatabase) Cleanup(ctx context.Context) error {
	if o.cleanup == nil {
		return errors.New("owned database cleanup is not registered")
	}
	return o.cleanup(ctx)
}

type adminContract struct {
	cfg      *pgx.ConnConfig
	cluster  string
	endpoint string
	adminURL string
}

// CreateOwnedDatabase validates the external test contract and creates one
// uniquely named database. It does not adopt an existing database.
func CreateOwnedDatabase(ctx context.Context) (OwnedDatabase, error) {
	raw := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	contract, err := validateAdminConfig(raw)
	if err != nil {
		return OwnedDatabase{}, err
	}
	name := "dwb_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	if !ownedNamePattern.MatchString(name) {
		return OwnedDatabase{}, errors.New("owned database name failed validation")
	}

	conn, err := pgx.Connect(ctx, contract.adminURL)
	if err != nil {
		return OwnedDatabase{}, redact(err, raw, contract.adminURL)
	}
	_, execErr := conn.Exec(ctx, "CREATE DATABASE "+name)
	closeErr := conn.Close(ctx)
	if execErr != nil {
		return OwnedDatabase{}, redact(execErr, raw, contract.adminURL)
	}
	if closeErr != nil {
		_ = dropOwned(ctx, contract.adminURL, name)
		return OwnedDatabase{}, redact(closeErr, raw, contract.adminURL)
	}

	ownedURL, err := databaseURL(contract.cfg, name)
	if err != nil {
		_ = dropOwned(ctx, contract.adminURL, name)
		return OwnedDatabase{}, err
	}
	return OwnedDatabase{
		URL:      ownedURL,
		Cluster:  contract.cluster,
		Endpoint: contract.endpoint,
		cleanup: func(ctx context.Context) error {
			return dropOwned(ctx, contract.adminURL, name)
		},
	}, nil
}

func validateAdminConfig(raw string) (adminContract, error) {
	if strings.TrimSpace(os.Getenv("REQUIRE_TEST_DATABASE")) != "1" {
		return adminContract{}, errors.New("REQUIRE_TEST_DATABASE=1 is required")
	}
	if raw == "" {
		return adminContract{}, errors.New("TEST_DATABASE_URL is required")
	}
	cfg, err := pgx.ParseConfig(raw)
	if err != nil {
		return adminContract{}, errors.New("TEST_DATABASE_URL is invalid")
	}
	if err := rejectConnectionOverrides(raw, cfg); err != nil {
		return adminContract{}, err
	}
	host := strings.Trim(strings.ToLower(cfg.Host), "[]")
	switch host {
	case "localhost", "127.0.0.1", "::1":
	default:
		return adminContract{}, errors.New("TEST_DATABASE_URL host is not loopback")
	}
	if cfg.User == "" || cfg.Database == "" || cfg.Port == 0 {
		return adminContract{}, errors.New("TEST_DATABASE_URL user, database, and port are required")
	}
	if !databaseNamePattern.MatchString(cfg.Database) {
		return adminContract{}, errors.New("TEST_DATABASE_URL database name failed validation")
	}
	cluster := strings.TrimSpace(os.Getenv("TEST_DATABASE_CLUSTER"))
	expectedPort, err := assignedPort(cluster)
	if err != nil {
		return adminContract{}, err
	}
	if cfg.Port != expectedPort {
		return adminContract{}, errors.New("TEST_DATABASE_CLUSTER endpoint does not match the assigned cluster")
	}
	adminURL, err := databaseURL(cfg, cfg.Database)
	if err != nil {
		return adminContract{}, err
	}
	return adminContract{
		cfg:      cfg,
		cluster:  cluster,
		endpoint: net.JoinHostPort(cfg.Host, strconv.Itoa(int(cfg.Port))),
		adminURL: adminURL,
	}, nil
}

func assignedPort(cluster string) (uint16, error) {
	switch cluster {
	case "grant":
		return 5432, nil
	case "policy":
		return 5433, nil
	default:
		return 0, errors.New("TEST_DATABASE_CLUSTER must be grant or policy")
	}
}

func rejectConnectionOverrides(raw string, cfg *pgx.ConnConfig) error {
	lower := strings.ToLower(raw)
	if strings.Contains(lower, "hostaddr=") || strings.Contains(lower, "options=") {
		return errors.New("TEST_DATABASE_URL connection override is not allowed")
	}
	if strings.Contains(cfg.Host, ",") || len(cfg.Fallbacks) > 0 {
		return errors.New("TEST_DATABASE_URL host list is not allowed")
	}
	if cfg.TLSConfig != nil {
		return errors.New("TEST_DATABASE_URL sslmode must be disable")
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Query().Get("sslmode") != "disable" {
		return errors.New("TEST_DATABASE_URL sslmode must be disable")
	}
	for key := range cfg.RuntimeParams {
		if !strings.EqualFold(key, "sslmode") {
			return errors.New("TEST_DATABASE_URL connection override is not allowed")
		}
	}
	return nil
}

func databaseURL(cfg *pgx.ConnConfig, database string) (string, error) {
	if database != cfg.Database && !ownedNamePattern.MatchString(database) {
		return "", errors.New("database name failed validation")
	}
	if !databaseNamePattern.MatchString(database) {
		return "", errors.New("database name failed validation")
	}
	u := &url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(cfg.User, cfg.Password),
		Host:     net.JoinHostPort(cfg.Host, strconv.Itoa(int(cfg.Port))),
		Path:     "/" + database,
		RawQuery: "sslmode=disable",
	}
	return u.String(), nil
}

func dropOwned(ctx context.Context, adminURL, name string) error {
	if !ownedNamePattern.MatchString(name) {
		return errors.New("refusing to drop a database outside the owned name pattern")
	}
	conn, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return redact(err, adminURL)
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	if err != nil {
		return redact(err, adminURL)
	}
	return nil
}

func redact(err error, secrets ...string) error {
	if err == nil {
		return nil
	}
	message := err.Error()
	for _, secret := range secrets {
		if secret != "" {
			message = strings.ReplaceAll(message, secret, "TEST_DATABASE_URL")
		}
	}
	for _, secret := range secrets {
		cfg, parseErr := pgx.ParseConfig(secret)
		if parseErr == nil && cfg.Password != "" {
			message = strings.ReplaceAll(message, cfg.Password, "REDACTED")
		}
	}
	return errors.New(message)
}
