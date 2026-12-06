package handlers

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/freight-platform/document-service/internal/platform/respond"
	"github.com/freight-platform/document-service/internal/service"
	"github.com/freight-platform/shared-go/internalauth"
)

const (
	ownershipGatewayCaller = "api-gateway"
	ownershipHeaderTenant  = "X-Tenant-ID"
	ownershipHeaderName    = "X-Internal-Service-Name"
	ownershipTokenEnv      = "DOCUMENT_OWNERSHIP_GATEWAY_TOKEN"
	ownershipDenyMessage   = "document resource authority denied"
	ownershipUnauthMessage = "internal service authentication failed"
)

// OwnershipHandler serves the gateway read-only document ownership proof.
type OwnershipHandler struct {
	docs  *service.DocumentService
	token string
}

func NewOwnershipHandler(docs *service.DocumentService, token string) *OwnershipHandler {
	return &OwnershipHandler{docs: docs, token: strings.TrimSpace(token)}
}

// NewOwnershipHandlerFromEnv uses DOCUMENT_OWNERSHIP_GATEWAY_TOKEN.
// An empty token fails closed. The variable does not enable write routes.
func NewOwnershipHandlerFromEnv(docs *service.DocumentService) *OwnershipHandler {
	return NewOwnershipHandler(docs, os.Getenv(ownershipTokenEnv))
}

func (h *OwnershipHandler) Get(w http.ResponseWriter, r *http.Request) {
	if h == nil || !h.authorized(r) {
		writeOwnershipError(w, http.StatusUnauthorized, "UNAUTHORIZED", ownershipUnauthMessage)
		return
	}
	if h.docs == nil {
		writeOwnershipError(w, http.StatusServiceUnavailable, "UNAVAILABLE", service.ErrOwnershipUnavailable.Error())
		return
	}
	req, ok := ownershipRequest(r)
	if !ok {
		writeOwnershipError(w, http.StatusForbidden, "FORBIDDEN", ownershipDenyMessage)
		return
	}
	proof, err := h.docs.ProveWriteOwnership(r.Context(), req)
	if err != nil {
		if errors.Is(err, service.ErrOwnershipUnavailable) {
			writeOwnershipError(w, http.StatusServiceUnavailable, "UNAVAILABLE", service.ErrOwnershipUnavailable.Error())
			return
		}
		writeOwnershipError(w, http.StatusForbidden, "FORBIDDEN", ownershipDenyMessage)
		return
	}
	respond.JSON(w, http.StatusOK, proof)
}

func (h *OwnershipHandler) authorized(r *http.Request) bool {
	if h.token == "" {
		return false
	}
	provided := strings.TrimSpace(r.Header.Get(internalauth.HeaderName))
	if subtle.ConstantTimeCompare([]byte(provided), []byte(h.token)) != 1 {
		return false
	}
	// The service name is not a credential. A matching name without the gateway token
	// already failed above. A valid token with any other name is still denied.
	return strings.TrimSpace(r.Header.Get(ownershipHeaderName)) == ownershipGatewayCaller
}

func ownershipRequest(r *http.Request) (service.OwnershipRequest, bool) {
	documentID, err := uuid.Parse(strings.TrimSpace(chi.URLParam(r, "documentId")))
	if err != nil {
		return service.OwnershipRequest{}, false
	}
	tenantID, err := uuid.Parse(strings.TrimSpace(r.Header.Get(ownershipHeaderTenant)))
	if err != nil {
		return service.OwnershipRequest{}, false
	}
	companyID, err := uuid.Parse(strings.TrimSpace(r.URL.Query().Get("company_id")))
	if err != nil {
		return service.OwnershipRequest{}, false
	}
	req := service.OwnershipRequest{
		TenantID:   tenantID,
		CompanyID:  companyID,
		DocumentID: documentID,
		Operation:  strings.TrimSpace(r.URL.Query().Get("operation")),
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("attachment_id")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return service.OwnershipRequest{}, false
		}
		req.AttachmentID = &id
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("document_version_id")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return service.OwnershipRequest{}, false
		}
		req.DocumentVersionID = &id
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("shipment_id")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return service.OwnershipRequest{}, false
		}
		req.ShipmentID = &id
	}
	return req, true
}

func writeOwnershipError(w http.ResponseWriter, status int, code, message string) {
	respond.JSON(w, status, map[string]any{
		"error": map[string]any{
			"code":    code,
			"message": message,
			"details": map[string]any{},
		},
	})
}
