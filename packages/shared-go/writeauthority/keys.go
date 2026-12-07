package writeauthority

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"strings"
	"sync"
)

// KeyMaterial holds an Ed25519 key for one kid+issuer.
type KeyMaterial struct {
	KID        string
	Issuer     string
	Public     ed25519.PublicKey
	Private    ed25519.PrivateKey // nil for verify-only
	Disabled   bool
	SigningKey bool // current signing key for issuer
}

// KeyRegistry maps kid -> key and enforces issuer binding.
type KeyRegistry struct {
	mu   sync.RWMutex
	keys map[string]KeyMaterial
}

func NewKeyRegistry() *KeyRegistry {
	return &KeyRegistry{keys: make(map[string]KeyMaterial)}
}

func (r *KeyRegistry) Register(m KeyMaterial) error {
	if r == nil {
		return ErrMissingVerifyKey
	}
	kid := strings.TrimSpace(m.KID)
	issuer := strings.TrimSpace(m.Issuer)
	if kid == "" || issuer == "" {
		return fmt.Errorf("%w: kid and issuer required", ErrInvalidClaims)
	}
	if issuer != IssuerGateway && issuer != IssuerShipment {
		return ErrUnknownIssuer
	}
	if len(m.Public) != ed25519.PublicKeySize {
		return fmt.Errorf("%w: invalid public key", ErrInvalidClaims)
	}
	if m.Private != nil && len(m.Private) != ed25519.PrivateKeySize {
		return fmt.Errorf("%w: invalid private key", ErrInvalidClaims)
	}
	if m.SigningKey && m.Private == nil {
		return ErrMissingSigningKey
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if m.SigningKey {
		for id, existing := range r.keys {
			if existing.Issuer == issuer && existing.SigningKey && id != kid {
				existing.SigningKey = false
				r.keys[id] = existing
			}
		}
	}
	m.KID = kid
	m.Issuer = issuer
	r.keys[kid] = m
	return nil
}

func (r *KeyRegistry) SigningKey(issuer string) (KeyMaterial, error) {
	if r == nil {
		return KeyMaterial{}, ErrMissingSigningKey
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, m := range r.keys {
		if m.Issuer == issuer && m.SigningKey && !m.Disabled && m.Private != nil {
			return m, nil
		}
	}
	return KeyMaterial{}, ErrMissingSigningKey
}

func (r *KeyRegistry) PublicKey(kid, issuer string) (ed25519.PublicKey, error) {
	if r == nil || len(r.keys) == 0 {
		return nil, ErrMissingVerifyKey
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	m, ok := r.keys[strings.TrimSpace(kid)]
	if !ok || m.Disabled {
		return nil, ErrUnknownKey
	}
	if m.Issuer != issuer {
		return nil, ErrKeyIssuerMismatch
	}
	return m.Public, nil
}

func (r *KeyRegistry) HasAnyKey() bool {
	if r == nil {
		return false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.keys) > 0
}

// ParseEd25519PrivatePEM parses PKCS8 or raw PKIX private PEM.
func ParseEd25519PrivatePEM(pemBytes []byte) (ed25519.PrivateKey, ed25519.PublicKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, nil, fmt.Errorf("%w: no pem block", ErrInvalidClaims)
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrInvalidClaims, err)
	}
	priv, ok := key.(ed25519.PrivateKey)
	if !ok {
		return nil, nil, fmt.Errorf("%w: not ed25519 private key", ErrInvalidClaims)
	}
	pub := priv.Public().(ed25519.PublicKey)
	return priv, pub, nil
}

// ParseEd25519PublicPEM parses PKIX public PEM.
func ParseEd25519PublicPEM(pemBytes []byte) (ed25519.PublicKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, fmt.Errorf("%w: no pem block", ErrInvalidClaims)
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidClaims, err)
	}
	pub, ok := key.(ed25519.PublicKey)
	if !ok {
		return nil, fmt.Errorf("%w: not ed25519 public key", ErrInvalidClaims)
	}
	return pub, nil
}

// GenerateKeyPair creates an ephemeral Ed25519 keypair for tests/fixtures.
func GenerateKeyPair() (ed25519.PublicKey, ed25519.PrivateKey, error) {
	return ed25519.GenerateKey(nil)
}

// MarshalPrivatePEM encodes private key as PKCS8 PEM.
func MarshalPrivatePEM(priv ed25519.PrivateKey) ([]byte, error) {
	b, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: b}), nil
}

// MarshalPublicPEM encodes public key as PKIX PEM.
func MarshalPublicPEM(pub ed25519.PublicKey) ([]byte, error) {
	b, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: b}), nil
}
