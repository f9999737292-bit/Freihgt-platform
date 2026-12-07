package writeauthority

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// Issuer mints WriteAuthorityGrant.v1 tokens for a single configured issuer identity.
type Issuer struct {
	issuer   string
	registry *KeyRegistry
	clock    Clock
}

func NewIssuer(issuer string, registry *KeyRegistry, clock Clock) (*Issuer, error) {
	if issuer != IssuerGateway && issuer != IssuerShipment {
		return nil, ErrUnknownIssuer
	}
	if registry == nil {
		return nil, ErrMissingSigningKey
	}
	if clock == nil {
		clock = SystemClock()
	}
	return &Issuer{issuer: issuer, registry: registry, clock: clock}, nil
}

// IssueInput is the caller-supplied grant intent before crypto.
type IssueInput struct {
	Subject            string
	ActKind            string
	ActService         string
	TenantID           string
	CompanyID          string
	Operation          Operation
	ResourceType       ResourceType
	ResourceID         *string
	ResourceBinding    map[string]any
	RequestBindingHash string
	TTL                time.Duration
}

func (i *Issuer) Issue(in IssueInput) (token string, claims GrantClaims, err error) {
	if i == nil || i.registry == nil {
		return "", GrantClaims{}, ErrMissingSigningKey
	}
	key, err := i.registry.SigningKey(i.issuer)
	if err != nil {
		return "", GrantClaims{}, err
	}
	if err := IssuerAllows(i.issuer, in.Operation); err != nil {
		return "", GrantClaims{}, err
	}
	ttl := in.TTL
	if ttl <= 0 {
		ttl = MaxTTL
	}
	if ttl > MaxTTL {
		return "", GrantClaims{}, ErrTTLExceeded
	}
	now := i.clock.Now().UTC()
	actService := in.ActService
	if actService == "" {
		if i.issuer == IssuerGateway {
			actService = ActServiceGateway
		} else {
			actService = ActServiceShipment
		}
	}
	c := GrantClaims{
		Issuer:             i.issuer,
		Audience:           Audience,
		KeyID:              key.KID,
		Subject:            in.Subject,
		ActKind:            in.ActKind,
		ActService:         actService,
		TenantID:           in.TenantID,
		CompanyID:          in.CompanyID,
		Operation:          in.Operation,
		ResourceType:       in.ResourceType,
		ResourceID:         in.ResourceID,
		ResourceBinding:    in.ResourceBinding,
		IssuedAt:           now.Unix(),
		ExpiresAt:          now.Add(ttl).Unix(),
		JWTID:              uuid.NewString(),
		RequestBindingHash: in.RequestBindingHash,
	}
	if err := c.ValidateShape(); err != nil {
		return "", GrantClaims{}, err
	}

	mapClaims := jwt.MapClaims{
		"iss":                  c.Issuer,
		"aud":                  c.Audience,
		"kid":                  c.KeyID,
		"sub":                  c.Subject,
		"act_kind":             c.ActKind,
		"act_service":          c.ActService,
		"tenant_id":            c.TenantID,
		"company_id":           c.CompanyID,
		"operation":            string(c.Operation),
		"resource_type":        string(c.ResourceType),
		"resource_binding":     c.ResourceBinding,
		"iat":                  c.IssuedAt,
		"exp":                  c.ExpiresAt,
		"jti":                  c.JWTID,
		"request_binding_hash": c.RequestBindingHash,
	}
	if c.ResourceID != nil {
		mapClaims["resource_id"] = *c.ResourceID
	} else {
		mapClaims["resource_id"] = nil
	}

	tok := jwt.NewWithClaims(jwt.SigningMethodEdDSA, mapClaims)
	tok.Header["kid"] = c.KeyID
	tok.Header["typ"] = TokenType
	tok.Header["alg"] = AlgorithmEdDSA

	signed, err := tok.SignedString(key.Private)
	if err != nil {
		return "", GrantClaims{}, fmt.Errorf("sign grant: %w", err)
	}
	return signed, c, nil
}
