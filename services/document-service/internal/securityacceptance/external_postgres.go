// Package securityacceptance creates a uniquely owned temporary database
// for mandatory document-security PostgreSQL tests.
//
// The helper accepts only an external loopback PostgreSQL URL. It never
// searches for or starts an embedded PostgreSQL binary.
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

var ownedNamePattern = regexp.MustCompile(`^dwb_[0-9a-f]{12}$`)

// OwnedDatabase is one temporary database created for a single test.
type OwnedDatabase struct {
	URL     string
	cleanup func(context.Context) error
}

// Cleanup drops only the database created for this test.
func (o OwnedDatabase) Cleanup(ctx context.Context) error {
	if o.cleanup == nil {
		return errors.New("owned database cleanup is not registered")
	}
	return o.cleanup(ctx)
}

// CreateOwnedDatabase validates the external test contract and creates one
// uniquely named database. It does not adopt an existing database.
func CreateOwnedDatabase(ctx context.Context) (OwnedDatabase, error) {
	raw := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL"))
	cfg, err := validateAdminConfig(raw)
	if err != nil {
		return OwnedDatabase{}, err
	}
	name := "dwb_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12]
	if !ownedNamePattern.MatchString(name) {
		return OwnedDatabase{}, errors.New("owned database name failed validation")
	}

	conn, err := pgx.Connect(ctx, raw)
	if err != nil {
		return OwnedDatabase{}, redact(err, raw)
	}
	_, execErr := conn.Exec(ctx, "CREATE DATABASE "+name)
	closeErr := conn.Close(ctx)
	if execErr != nil {
		return OwnedDatabase{}, redact(execErr, raw)
	}
	if closeErr != nil {
		_ = dropOwned(ctx, raw, name)
		return OwnedDatabase{}, redact(closeErr, raw)
	}

	ownedURL, err := databaseURL(cfg, name)
	if err != nil {
		_ = dropOwned(ctx, raw, name)
		return OwnedDatabase{}, err
	}
	return OwnedDatabase{
		URL: ownedURL,
		cleanup: func(ctx context.Context) error {
			return dropOwned(ctx, raw, name)
		},
	}, nil
}

func validateAdminConfig(raw string) (*pgx.ConnConfig, error) {
	if strings.TrimSpace(os.Getenv("REQUIRE_TEST_DATABASE")) != "1" {
		return nil, errors.New("REQUIRE_TEST_DATABASE=1 is required")
	}
	if raw == "" {
		return nil, errors.New("TEST_DATABASE_URL is required")
	}
	cfg, err := pgx.ParseConfig(raw)
	if err != nil {
		return nil, errors.New("TEST_DATABASE_URL is invalid")
	}
	host := strings.Trim(strings.ToLower(cfg.Host), "[]")
	switch host {
	case "localhost", "127.0.0.1", "::1":
	default:
		return nil, errors.New("TEST_DATABASE_URL host is not loopback")
	}
	if cfg.Port == 0 || cfg.User == "" || cfg.Database == "" {
		return nil, errors.New("TEST_DATABASE_URL user, database, and port are required")
	}
	mode := cfg.RuntimeParams["sslmode"]
	if mode != "" && mode != "disable" {
		return nil, errors.New("TEST_DATABASE_URL sslmode must be disable")
	}
	return cfg, nil
}

func databaseURL(cfg *pgx.ConnConfig, database string) (string, error) {
	if !ownedNamePattern.MatchString(database) {
		return "", errors.New("owned database name failed validation")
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

func redact(err error, raw string) error {
	if err == nil {
		return nil
	}
	message := err.Error()
	if raw != "" {
		message = strings.ReplaceAll(message, raw, "TEST_DATABASE_URL")
	}
	cfg, parseErr := pgx.ParseConfig(raw)
	if parseErr == nil && cfg.Password != "" {
		message = strings.ReplaceAll(message, cfg.Password, "REDACTED")
	}
	return errors.New(message)
}
