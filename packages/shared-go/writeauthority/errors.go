package writeauthority

import "errors"

var (
	ErrUnknownIssuer          = errors.New("writeauthority: unknown issuer")
	ErrOperationNotAllowed    = errors.New("writeauthority: operation not allowed for issuer")
	ErrInvalidClaims          = errors.New("writeauthority: invalid claims")
	ErrInvalidAudience        = errors.New("writeauthority: invalid audience")
	ErrInvalidAlgorithm       = errors.New("writeauthority: invalid algorithm")
	ErrUnknownKey             = errors.New("writeauthority: unknown or disabled key")
	ErrKeyIssuerMismatch      = errors.New("writeauthority: key kid not bound to issuer")
	ErrMissingSigningKey      = errors.New("writeauthority: signing key not configured")
	ErrMissingVerifyKey       = errors.New("writeauthority: verify key not configured")
	ErrExpired                = errors.New("writeauthority: grant expired")
	ErrNotYetValid            = errors.New("writeauthority: grant not yet valid")
	ErrTTLExceeded            = errors.New("writeauthority: grant TTL exceeds maximum")
	ErrInvalidSignature       = errors.New("writeauthority: invalid signature")
	ErrDuplicateJSONKey       = errors.New("writeauthority: duplicate JSON object key")
	ErrTrailingJSON           = errors.New("writeauthority: trailing JSON content")
	ErrInvalidJSON            = errors.New("writeauthority: invalid JSON")
	ErrRequestBindingMismatch = errors.New("writeauthority: request binding mismatch")
	ErrResourceBinding        = errors.New("writeauthority: invalid resource binding")
	ErrVerifyOnly             = errors.New("writeauthority: registry is verify-only")
)
