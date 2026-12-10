package http

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/google/uuid"

	apperrors "github.com/freight-platform/analytics-service/internal/platform/errors"
	"github.com/freight-platform/analytics-service/internal/platform/respond"
)

// Ingress authenticates api-gateway by ANALYTICS_GATEWAY_CALLER_TOKEN.
// X-Internal-Service-Name must name that same caller and is not a credential.
// INTERNAL_SERVICE_TOKEN is not accepted.

const (
	headerToken            = "X-Internal-Service-Token"
	headerCaller           = "X-Internal-Service-Name"
	headerTenant           = "X-Tenant-ID"
	headerAnalyticsScope   = "X-Analytics-Scope"
	headerAnalyticsCompany = "X-Analytics-Company-ID"
	authorizedCaller       = "api-gateway"
)

type scopeValue struct {
	Kind      string
	CompanyID string
}

func requireGateway(token string) func(http.Handler) http.Handler {
	expected := strings.TrimSpace(token)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if expected == "" || !fixedEqual(r.Header.Get(headerToken), expected) {
				respond.Error(w, apperrors.Unauthorized("internal service authentication failed"))
				return
			}
			caller := strings.TrimSpace(r.Header.Get(headerCaller))
			if caller == "" {
				respond.Error(w, apperrors.Forbidden("internal caller is required"))
				return
			}
			if caller != authorizedCaller {
				respond.Error(w, apperrors.Forbidden("caller is not allowed to read analytics"))
				return
			}
			tenantID, err := verifiedTenant(r.Header.Get(headerTenant))
			if err != nil {
				respond.Error(w, err)
				return
			}
			scope, err := verifiedScope(r.Header.Get(headerAnalyticsScope), r.Header.Get(headerAnalyticsCompany))
			if err != nil {
				respond.Error(w, err)
				return
			}
			ctx := withScope(withTenant(r.Context(), tenantID), scope)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func verifiedScope(kind, companyID string) (scopeValue, error) {
	kind = strings.TrimSpace(kind)
	companyID = strings.TrimSpace(companyID)
	switch kind {
	case "TENANT":
		if companyID != "" {
			return scopeValue{}, apperrors.Forbidden("analytics company scope is not available")
		}
		return scopeValue{Kind: kind}, nil
	case "CARRIER":
		return scopeValue{}, apperrors.Forbidden("analytics company scope is not available")
	case "SHIPPER":
		parsed, err := uuid.Parse(companyID)
		if err != nil || parsed == uuid.Nil {
			return scopeValue{}, apperrors.Forbidden("analytics company scope is not available")
		}
		return scopeValue{Kind: kind, CompanyID: parsed.String()}, nil
	default:
		return scopeValue{}, apperrors.Forbidden("analytics company scope is not available")
	}
}

func verifiedTenant(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", apperrors.Unauthorized("tenant context is required")
	}
	parsed, err := uuid.Parse(raw)
	if err != nil || parsed == uuid.Nil {
		return "", apperrors.Validation("tenant_id is required")
	}
	return parsed.String(), nil
}

func fixedEqual(provided, expected string) bool {
	provided = strings.TrimSpace(provided)
	if provided == "" || expected == "" {
		return false
	}
	if len(provided) != len(expected) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}
