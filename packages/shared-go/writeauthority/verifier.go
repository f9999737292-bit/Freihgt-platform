package writeauthority

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Verifier validates WriteAuthorityGrant.v1 tokens using public keys only.
type Verifier struct {
	registry *KeyRegistry
	clock    Clock
	skew     time.Duration
}

// NewVerifier constructs a verify-only checker. Private keys are never required.
func NewVerifier(registry *KeyRegistry, clock Clock) (*Verifier, error) {
	if registry == nil || !registry.HasAnyKey() {
		return nil, ErrMissingVerifyKey
	}
	if clock == nil {
		clock = SystemClock()
	}
	return &Verifier{registry: registry, clock: clock, skew: ClockSkew}, nil
}

func (v *Verifier) Verify(tokenString string) (GrantClaims, error) {
	if v == nil || v.registry == nil || !v.registry.HasAnyKey() {
		return GrantClaims{}, ErrMissingVerifyKey
	}
	tokenString = strings.TrimSpace(tokenString)
	if tokenString == "" {
		return GrantClaims{}, ErrInvalidClaims
	}

	parsed, err := jwt.Parse(tokenString, func(t *jwt.Token) (any, error) {
		if t.Method == nil || t.Method.Alg() != AlgorithmEdDSA {
			return nil, ErrInvalidAlgorithm
		}
		if _, ok := t.Method.(*jwt.SigningMethodEd25519); !ok {
			return nil, ErrInvalidAlgorithm
		}
		alg, _ := t.Header["alg"].(string)
		if alg != AlgorithmEdDSA {
			return nil, ErrInvalidAlgorithm
		}
		typ, _ := t.Header["typ"].(string)
		if typ != "" && typ != TokenType {
			return nil, fmt.Errorf("%w: typ", ErrInvalidClaims)
		}
		kid, _ := t.Header["kid"].(string)
		if strings.TrimSpace(kid) == "" {
			return nil, fmt.Errorf("%w: kid header required", ErrUnknownKey)
		}
		claims, ok := t.Claims.(jwt.MapClaims)
		if !ok {
			return nil, ErrInvalidClaims
		}
		iss, _ := claims["iss"].(string)
		return v.registry.PublicKey(kid, iss)
	}, jwt.WithValidMethods([]string{AlgorithmEdDSA}), jwt.WithoutClaimsValidation())
	if err != nil {
		switch err {
		case ErrInvalidAlgorithm, ErrUnknownKey, ErrKeyIssuerMismatch, ErrMissingVerifyKey:
			return GrantClaims{}, err
		}
		if strings.Contains(err.Error(), "algorithm") || strings.Contains(err.Error(), "signing method") {
			return GrantClaims{}, ErrInvalidAlgorithm
		}
		return GrantClaims{}, fmt.Errorf("%w: %v", ErrInvalidSignature, err)
	}
	if !parsed.Valid {
		return GrantClaims{}, ErrInvalidSignature
	}
	mapClaims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		return GrantClaims{}, ErrInvalidClaims
	}
	c, err := claimsFromMap(mapClaims, parsed.Header)
	if err != nil {
		return GrantClaims{}, err
	}
	if err := c.ValidateShape(); err != nil {
		return GrantClaims{}, err
	}
	skew := v.skew
	if skew == 0 {
		skew = ClockSkew
	}
	if err := c.ValidateTime(v.clock.Now(), skew); err != nil {
		return GrantClaims{}, err
	}
	return c, nil
}

func claimsFromMap(m jwt.MapClaims, header map[string]any) (GrantClaims, error) {
	getString := func(key string) string {
		if v, ok := m[key].(string); ok {
			return v
		}
		return ""
	}
	getInt64 := func(key string) (int64, error) {
		switch v := m[key].(type) {
		case float64:
			return int64(v), nil
		case int64:
			return v, nil
		case json.Number:
			return v.Int64()
		default:
			return 0, fmt.Errorf("%w: %s", ErrInvalidClaims, key)
		}
	}
	iat, err := getInt64("iat")
	if err != nil {
		return GrantClaims{}, err
	}
	exp, err := getInt64("exp")
	if err != nil {
		return GrantClaims{}, err
	}
	var resourceID *string
	switch v := m["resource_id"].(type) {
	case nil:
		resourceID = nil
	case string:
		if v != "" {
			resourceID = &v
		}
	default:
		return GrantClaims{}, fmt.Errorf("%w: resource_id", ErrInvalidClaims)
	}
	binding, _ := m["resource_binding"].(map[string]any)
	kid := getString("kid")
	if kid == "" {
		if hk, ok := header["kid"].(string); ok {
			kid = hk
		}
	}
	return GrantClaims{
		Issuer:             getString("iss"),
		Audience:           audienceFromClaim(m["aud"]),
		KeyID:              kid,
		Subject:            getString("sub"),
		ActKind:            getString("act_kind"),
		ActService:         getString("act_service"),
		TenantID:           getString("tenant_id"),
		CompanyID:          getString("company_id"),
		Operation:          Operation(getString("operation")),
		ResourceType:       ResourceType(getString("resource_type")),
		ResourceID:         resourceID,
		ResourceBinding:    binding,
		IssuedAt:           iat,
		ExpiresAt:          exp,
		JWTID:              getString("jti"),
		RequestBindingHash: getString("request_binding_hash"),
	}, nil
}

func audienceFromClaim(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []any:
		if len(t) > 0 {
			if s, ok := t[0].(string); ok {
				return s
			}
		}
	case []string:
		if len(t) > 0 {
			return t[0]
		}
	}
	return ""
}
