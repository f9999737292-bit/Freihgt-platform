package writeauthorityissuer

import (
	"fmt"
	"os"
	"strings"

	"github.com/freight-platform/shared-go/writeauthority"
)

// Config controls gateway write-grant issuance. Default Enabled=false preserves
// pre-A1 proxy behaviour (document-service PR #408 deny remains authoritative).
type Config struct {
	Enabled       bool
	GatewayKID    string
	PrivateKeyPEM string
	// Optional additional verify pubs for rotation self-checks (kid=pem).
}

func LoadConfigFromEnv() (Config, error) {
	enabled := false
	if raw := strings.TrimSpace(os.Getenv("WRITE_AUTHORITY_ENABLED")); raw != "" {
		switch strings.ToLower(raw) {
		case "1", "true", "yes", "on":
			enabled = true
		case "0", "false", "no", "off":
			enabled = false
		default:
			return Config{}, fmt.Errorf("invalid WRITE_AUTHORITY_ENABLED")
		}
	}
	cfg := Config{
		Enabled:       enabled,
		GatewayKID:    strings.TrimSpace(os.Getenv("WRITE_AUTHORITY_GATEWAY_KID")),
		PrivateKeyPEM: strings.TrimSpace(os.Getenv("WRITE_AUTHORITY_GATEWAY_PRIVATE_KEY_PEM")),
	}
	if enabled {
		if cfg.GatewayKID == "" || cfg.PrivateKeyPEM == "" {
			return Config{}, fmt.Errorf("WRITE_AUTHORITY_GATEWAY_KID and WRITE_AUTHORITY_GATEWAY_PRIVATE_KEY_PEM required when WRITE_AUTHORITY_ENABLED=true")
		}
		if _, _, err := writeauthority.ParseEd25519PrivatePEM([]byte(cfg.PrivateKeyPEM)); err != nil {
			return Config{}, fmt.Errorf("invalid WRITE_AUTHORITY_GATEWAY_PRIVATE_KEY_PEM: %w", err)
		}
	}
	return cfg, nil
}

func (c Config) BuildRegistry() (*writeauthority.KeyRegistry, error) {
	reg := writeauthority.NewKeyRegistry()
	if !c.Enabled {
		return reg, nil
	}
	priv, pub, err := writeauthority.ParseEd25519PrivatePEM([]byte(c.PrivateKeyPEM))
	if err != nil {
		return nil, err
	}
	if err := reg.Register(writeauthority.KeyMaterial{
		KID:        c.GatewayKID,
		Issuer:     writeauthority.IssuerGateway,
		Public:     pub,
		Private:    priv,
		SigningKey: true,
	}); err != nil {
		return nil, err
	}
	return reg, nil
}
