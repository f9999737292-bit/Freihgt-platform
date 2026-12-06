package writeauthorityissuer

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/freight-platform/api-gateway/internal/companycontext"
	gwmiddleware "github.com/freight-platform/api-gateway/internal/http/middleware"
	apperrors "github.com/freight-platform/api-gateway/internal/platform/errors"
	"github.com/freight-platform/api-gateway/internal/platform/respond"
	"github.com/freight-platform/api-gateway/internal/routeauth"
	"github.com/freight-platform/shared-go/writeauthority"
)

// IssuerMiddleware attaches document write grants for allowlisted gateway operations.
type IssuerMiddleware struct {
	enabled      bool
	issuer       *writeauthority.Issuer
	identity     *companycontext.IdentityClient
	authority    ResourceAuthority
	docAuthority DocumentResourceAuthority
	permissions  PermissionAuthority
	clock        writeauthority.Clock
}

func NewIssuerMiddleware(enabled bool, registry *writeauthority.KeyRegistry, identity *companycontext.IdentityClient, authority ResourceAuthority, permissions PermissionAuthority, docAuthority DocumentResourceAuthority) (*IssuerMiddleware, error) {
	if authority == nil {
		authority = UnavailableAuthority{}
	}
	if docAuthority == nil {
		docAuthority = UnavailableDocumentAuthority{}
	}
	if permissions == nil {
		if identity != nil {
			permissions = NewIdentityPermissionAuthority(identity)
		} else {
			permissions = DenyPermissionAuthority{}
		}
	}
	var iss *writeauthority.Issuer
	var err error
	if enabled {
		iss, err = writeauthority.NewIssuer(writeauthority.IssuerGateway, registry, writeauthority.SystemClock())
		if err != nil {
			return nil, err
		}
	}
	return &IssuerMiddleware{
		enabled:      enabled,
		issuer:       iss,
		identity:     identity,
		authority:    authority,
		docAuthority: docAuthority,
		permissions:  permissions,
		clock:        writeauthority.SystemClock(),
	}, nil
}

// StripClientWriteGrant removes any client-supplied write grant header values.
// Safe for duplicate and mixed-case header names (net/http canonicalization).
func StripClientWriteGrant(header http.Header) {
	if header == nil {
		return
	}
	header.Del(writeauthority.HeaderWriteGrant)
}

// ClientGrantStripMiddleware removes untrusted client grants at the trusted gateway entry boundary
// before routing, independent of issuer enabled state.
func ClientGrantStripMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		StripClientWriteGrant(r.Header)
		next.ServeHTTP(w, r)
	})
}

func (m *IssuerMiddleware) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// J-002/J-003: strip untrusted grant on every documents path before any branch or next.
		if isDocumentsPath(r.URL.Path) {
			StripClientWriteGrant(r.Header)
		}

		if !isDocumentWrite(r.Method, r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		// Never expose grant mint for signing-recovery (remains dedicated 403 gate).
		if strings.HasSuffix(r.URL.Path, "/signing-recovery") {
			next.ServeHTTP(w, r)
			return
		}

		gwmiddleware.StripUntrustedIdentityHeaders(r.Header)
		companycontext.StripUntrustedCompanyHeaders(r.Header)
		StripClientWriteGrant(r.Header)

		if !m.enabled {
			// A1 default: leave PR #408 deny path unchanged.
			next.ServeHTTP(w, r)
			return
		}
		if m.issuer == nil {
			respond.Error(w, apperrors.AuthDependencyUnavailable("write authority is not configured"))
			return
		}

		ac, err := gwmiddleware.MustAuthContext(r.Context())
		if err != nil {
			respond.Error(w, apperrors.Unauthorized("verified user context is required"))
			return
		}

		body, err := readBody(r)
		if err != nil {
			respond.Error(w, apperrors.Validation("invalid request body", nil))
			return
		}

		op, resourceType, resourceID, binding, companyID, err := mapDocumentWrite(r.Method, r.URL.Path, body)
		if err != nil {
			respond.Error(w, apperrors.Forbidden("document write operation is not authorized for grant issuance"))
			return
		}

		membershipOK, lookupErr := m.requireActiveMembership(r, ac, companyID)
		if lookupErr != nil {
			respond.Error(w, lookupErr)
			return
		}
		if !membershipOK {
			// PLATFORM_ADMIN cross-company remains DEFAULT_DENY.
			respond.Error(w, apperrors.Forbidden("company membership required"))
			return
		}

		perm, ok := permissionForOperation(op)
		if !ok || perm == "" {
			respond.Error(w, apperrors.Forbidden("document write permission is unknown"))
			return
		}
		reqCtx := routeauth.RequestContext{TenantID: ac.TenantID, UserID: ac.UserID, AuthToken: ac.AuthToken}
		hasPerm, permErr := m.permissions.HasPermission(r.Context(), reqCtx, ac.UserID, companyID, perm)
		if permErr != nil {
			respond.Error(w, m.mapAuthorityError(permErr))
			return
		}
		if !hasPerm {
			// Membership does not replace RBAC permission.
			respond.Error(w, apperrors.Forbidden("document write permission denied"))
			return
		}

		idem := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
		if op == writeauthority.OpDocumentCreate {
			if idem == "" {
				respond.Error(w, apperrors.Validation("Idempotency-Key is required for document.create", nil))
				return
			}
			shipmentID, _ := binding[writeauthority.PinRelatedEntityID].(string)
			if _, err := m.authority.ProveShipmentParent(r.Context(), ac.TenantID, shipmentID, companyID); err != nil {
				if errors.Is(err, ErrResourceAuthorityUnavailable) {
					respond.Error(w, apperrors.AuthDependencyUnavailable("shipment resource authority is unavailable"))
					return
				}
				respond.Error(w, apperrors.Forbidden("shipment resource authority denied"))
				return
			}
		} else {
			// Non-create mutations require document/attachment ownership proof.
			// Shipment parent proof is never a universal allow for existing documents.
			docID := ""
			if resourceID != nil {
				docID = *resourceID
			}
			proofReq := DocumentWriteProofRequest{
				TenantID:   ac.TenantID,
				CompanyID:  companyID,
				DocumentID: docID,
				Operation:  string(op),
			}
			if raw, ok := binding[writeauthority.PinAttachmentID].(string); ok && strings.TrimSpace(raw) != "" {
				v := strings.TrimSpace(raw)
				proofReq.AttachmentID = &v
			}
			if versionID, ok := optionalUUIDField(body, "document_version_id", "documentVersionId"); ok {
				proofReq.DocumentVersionID = &versionID
			}
			if shipmentID, ok := optionalUUIDField(body, "shipment_id", "shipmentId"); ok {
				proofReq.ShipmentID = &shipmentID
			}
			if err := m.docAuthority.ProveDocumentWrite(r.Context(), proofReq); err != nil {
				if errors.Is(err, ErrDocumentResourceAuthorityUnavailable) {
					respond.Error(w, apperrors.AuthDependencyUnavailable("document resource authority is unavailable"))
					return
				}
				respond.Error(w, apperrors.Forbidden("document resource authority denied"))
				return
			}
		}

		rbh, err := writeauthority.HashRawBody(r.Method, r.URL.Path, idem, body, "", nil, "", "")
		if err != nil {
			respond.Error(w, apperrors.Validation("invalid request binding", map[string]any{"error": err.Error()}))
			return
		}

		token, _, err := m.issuer.Issue(writeauthority.IssueInput{
			Subject:            ac.UserID,
			ActKind:            writeauthority.ActKindUser,
			ActService:         writeauthority.ActServiceGateway,
			TenantID:           ac.TenantID,
			CompanyID:          companyID,
			Operation:          op,
			ResourceType:       resourceType,
			ResourceID:         resourceID,
			ResourceBinding:    binding,
			RequestBindingHash: rbh,
			TTL:                writeauthority.MaxTTL,
		})
		if err != nil {
			respond.Error(w, apperrors.Forbidden("write grant issuance denied"))
			return
		}

		// Downstream-only header. Never write grant into response body/logs.
		r.Header.Set(writeauthority.HeaderWriteGrant, token)
		r.Header.Set("X-Company-ID", companyID)
		r.Header.Set("X-Tenant-ID", ac.TenantID)
		r.Header.Set("X-User-ID", ac.UserID)
		next.ServeHTTP(w, r)
	})
}

func (m *IssuerMiddleware) mapAuthorityError(err error) error {
	switch {
	case errors.Is(err, routeauth.ErrIdentityUnauthorized):
		return apperrors.Unauthorized("invalid or expired token")
	case errors.Is(err, routeauth.ErrIdentityForbidden):
		return apperrors.Forbidden("insufficient permission")
	case errors.Is(err, ErrPermissionAuthorityUnavailable):
		return apperrors.AuthDependencyUnavailable("permission authority is temporarily unavailable")
	case errors.Is(err, ErrDocumentResourceAuthorityUnavailable):
		return apperrors.AuthDependencyUnavailable("document resource authority is unavailable")
	case errors.Is(err, ErrResourceAuthorityUnavailable):
		return apperrors.AuthDependencyUnavailable("shipment resource authority is unavailable")
	default:
		return apperrors.AuthDependencyUnavailable("authentication service is temporarily unavailable")
	}
}

func (m *IssuerMiddleware) requireActiveMembership(r *http.Request, ac gwmiddleware.AuthContext, companyID string) (bool, error) {
	if m.identity == nil {
		return false, apperrors.AuthDependencyUnavailable("identity service is temporarily unavailable")
	}
	reqCtx := routeauth.RequestContext{TenantID: ac.TenantID, UserID: ac.UserID, AuthToken: ac.AuthToken}
	memberships, err := m.identity.ListUserCompanies(r.Context(), reqCtx, ac.UserID)
	if err != nil {
		switch {
		case errors.Is(err, routeauth.ErrIdentityUnauthorized):
			return false, apperrors.Unauthorized("invalid or expired token")
		case errors.Is(err, routeauth.ErrIdentityForbidden):
			return false, apperrors.Forbidden("insufficient permission")
		default:
			return false, apperrors.AuthDependencyUnavailable("authentication service is temporarily unavailable")
		}
	}
	for _, item := range memberships {
		if strings.EqualFold(strings.TrimSpace(item.CompanyID), companyID) {
			return true, nil
		}
	}
	return false, nil
}

func isDocumentsPath(path string) bool {
	return path == "/api/v1/documents" || strings.HasPrefix(path, "/api/v1/documents/")
}

func isDocumentWrite(method, path string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return false
	}
	return isDocumentsPath(path)
}

func mapDocumentWrite(method, path string, body []byte) (writeauthority.Operation, writeauthority.ResourceType, *string, map[string]any, string, error) {
	path = strings.TrimSuffix(path, "/")
	companyID := ""
	binding := map[string]any{}

	var payload map[string]any
	if len(body) > 0 {
		canon, err := writeauthority.CanonicalJSON(body)
		if err != nil {
			return "", "", nil, nil, "", err
		}
		if err := json.Unmarshal(canon, &payload); err != nil {
			return "", "", nil, nil, "", err
		}
	} else {
		payload = map[string]any{}
	}

	switch {
	case method == http.MethodPost && path == "/api/v1/documents":
		relType, _ := stringField(payload, "related_entity_type", "relatedEntityType")
		relID, _ := stringField(payload, "related_entity_id", "relatedEntityId")
		owner, _ := stringField(payload, "owner_company_id", "ownerCompanyId")
		if relType != "SHIPMENT" || relID == "" || owner == "" {
			return "", "", nil, nil, "", errors.New("create requires SHIPMENT parent and owner_company_id")
		}
		if _, err := uuid.Parse(relID); err != nil {
			return "", "", nil, nil, "", errors.New("invalid related_entity_id")
		}
		if _, err := uuid.Parse(owner); err != nil {
			return "", "", nil, nil, "", errors.New("invalid owner_company_id")
		}
		companyID = owner
		binding[writeauthority.PinRelatedEntityType] = "SHIPMENT"
		binding[writeauthority.PinRelatedEntityID] = relID
		binding[writeauthority.PinOwnerCompanyID] = owner
		return writeauthority.OpDocumentCreate, writeauthority.ResourceParentResource, nil, binding, companyID, nil

	case method == http.MethodPost && strings.HasSuffix(path, "/files"):
		docID, companyID, err := documentIDAndCompany(path, payload)
		if err != nil {
			return "", "", nil, nil, "", err
		}
		binding[writeauthority.PinDocumentID] = docID
		return writeauthority.OpDocumentFileUpload, writeauthority.ResourceDocument, &docID, binding, companyID, nil

	case method == http.MethodPost && strings.Contains(path, "/attachments/") && strings.HasSuffix(path, "/finalize"):
		docID, attID, companyID, err := documentAttachmentIDs(path, payload)
		if err != nil {
			return "", "", nil, nil, "", err
		}
		binding[writeauthority.PinDocumentID] = docID
		binding[writeauthority.PinAttachmentID] = attID
		return writeauthority.OpDocumentAttachmentFinalize, writeauthority.ResourceAttachment, &docID, binding, companyID, nil

	case method == http.MethodPost && strings.HasSuffix(path, "/attachments"):
		docID, companyID, err := documentIDAndCompany(path, payload)
		if err != nil {
			return "", "", nil, nil, "", err
		}
		binding[writeauthority.PinDocumentID] = docID
		return writeauthority.OpDocumentAttachmentCreate, writeauthority.ResourceDocument, &docID, binding, companyID, nil

	case method == http.MethodPost && strings.HasSuffix(path, "/ready-for-signing"):
		docID, companyID, err := documentIDAndCompany(path, payload)
		if err != nil {
			return "", "", nil, nil, "", err
		}
		binding[writeauthority.PinDocumentID] = docID
		return writeauthority.OpDocumentReadyForSigning, writeauthority.ResourceDocument, &docID, binding, companyID, nil

	case method == http.MethodPost && strings.HasSuffix(path, "/cancel"):
		docID, companyID, err := documentIDAndCompany(path, payload)
		if err != nil {
			return "", "", nil, nil, "", err
		}
		binding[writeauthority.PinDocumentID] = docID
		return writeauthority.OpDocumentCancel, writeauthority.ResourceDocument, &docID, binding, companyID, nil

	case method == http.MethodPost && strings.HasSuffix(path, "/archive"):
		docID, companyID, err := documentIDAndCompany(path, payload)
		if err != nil {
			return "", "", nil, nil, "", err
		}
		binding[writeauthority.PinDocumentID] = docID
		return writeauthority.OpDocumentArchive, writeauthority.ResourceDocument, &docID, binding, companyID, nil
	}
	return "", "", nil, nil, "", errors.New("operation outside gateway allowlist")
}

func documentIDAndCompany(path string, payload map[string]any) (string, string, error) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	// api/v1/documents/{id}/...
	if len(parts) < 4 || parts[2] != "documents" {
		return "", "", errors.New("document id missing")
	}
	docID := parts[3]
	if _, err := uuid.Parse(docID); err != nil {
		return "", "", errors.New("invalid document id")
	}
	companyID, _ := stringField(payload, "owner_company_id", "ownerCompanyId", "company_id", "companyId")
	if companyID == "" {
		return "", "", errors.New("company_id required")
	}
	if _, err := uuid.Parse(companyID); err != nil {
		return "", "", errors.New("invalid company_id")
	}
	return docID, companyID, nil
}

func documentAttachmentIDs(path string, payload map[string]any) (string, string, string, error) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	// api/v1/documents/{id}/attachments/{attachmentId}/finalize
	if len(parts) < 6 {
		return "", "", "", errors.New("attachment path invalid")
	}
	docID := parts[3]
	attID := parts[5]
	if _, err := uuid.Parse(docID); err != nil {
		return "", "", "", errors.New("invalid document id")
	}
	if _, err := uuid.Parse(attID); err != nil {
		return "", "", "", errors.New("invalid attachment id")
	}
	companyID, _ := stringField(payload, "owner_company_id", "ownerCompanyId", "company_id", "companyId")
	if companyID == "" {
		return "", "", "", errors.New("company_id required")
	}
	return docID, attID, companyID, nil
}

func stringField(m map[string]any, keys ...string) (string, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s), true
			}
		}
	}
	return "", false
}

func optionalUUIDField(body []byte, keys ...string) (string, bool) {
	if len(bytes.TrimSpace(body)) == 0 {
		return "", false
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", false
	}
	raw, ok := stringField(payload, keys...)
	if !ok {
		return "", false
	}
	if _, err := uuid.Parse(raw); err != nil {
		return "", false
	}
	return raw, true
}

func readBody(r *http.Request) ([]byte, error) {
	if r.Body == nil {
		return []byte("{}"), nil
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	_ = r.Body.Close()
	r.Body = io.NopCloser(bytes.NewReader(raw))
	if len(bytes.TrimSpace(raw)) == 0 {
		return []byte("{}"), nil
	}
	return raw, nil
}
