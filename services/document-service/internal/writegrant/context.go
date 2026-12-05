package writegrant

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/freight-platform/shared-go/writeauthority"
)

type contextKey struct{}

// Verified is the grant accepted by the verify-only checker.
// Handlers read it from the request context. Client identity headers are not a substitute.
type Verified struct {
	Claims         writeauthority.GrantClaims
	IdempotencyKey string
	Replay         bool
}

var (
	ErrConflict     = errors.New("write grant request binding conflict")
	ErrUnavailable  = errors.New("write grant ledger unavailable")
	ErrMissingGrant = errors.New("write grant context is required")
	ErrUnsafeRole   = errors.New("write grant database role is not safe")
)

const runtimeRole = "document_runtime"

type protectedKey struct{}

// MarkProtected marks one in-process call as a protected write entrypoint.
// It is not a request header and it is not a bypass.
func MarkProtected(ctx context.Context) context.Context {
	return context.WithValue(ctx, protectedKey{}, true)
}

func Protected(ctx context.Context) bool {
	marked, _ := ctx.Value(protectedKey{}).(bool)
	return marked
}

func WithVerified(ctx context.Context, v Verified) context.Context {
	return context.WithValue(ctx, contextKey{}, v)
}

func From(ctx context.Context) (Verified, bool) {
	v, ok := ctx.Value(contextKey{}).(Verified)
	return v, ok
}

func Present(ctx context.Context) bool {
	_, ok := From(ctx)
	return ok
}

func Pin(claims writeauthority.GrantClaims, key string) string {
	raw, ok := claims.ResourceBinding[key]
	if !ok || raw == nil {
		return ""
	}
	switch value := raw.(type) {
	case string:
		return value
	case json.Number:
		return value.String()
	case float64:
		if value == float64(int64(value)) {
			return strconv.FormatInt(int64(value), 10)
		}
		return strconv.FormatFloat(value, 'f', -1, 64)
	default:
		return ""
	}
}
