package writeauthorityissuer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/freight-platform/api-gateway/internal/platform/httpredirect"
	"github.com/freight-platform/shared-go/writeauthority"
)

const (
	documentOwnerAuthority = "document_owner"
	ownershipServiceName   = "api-gateway"
	attachmentStatusDraft  = "DRAFT"
	maxDocumentAuthBody    = 64 << 10
	defaultDocumentAuthTTL = 3 * time.Second
)

// DocumentAuthorityClient calls document-service ownership proof endpoint (A2B).
type DocumentAuthorityClient struct {
	httpClient *http.Client
	baseURL    string
	token      string
}

type documentOwnershipResponse struct {
	Authority         string `json:"authority"`
	DocumentID        string `json:"document_id"`
	TenantID          string `json:"tenant_id"`
	OwnerCompanyID    string `json:"owner_company_id"`
	DocumentStatus    string `json:"document_status"`
	DocumentVersion   int    `json:"document_version"`
	RelatedEntityType string `json:"related_entity_type"`
	RelatedEntityID   string `json:"related_entity_id"`
	ShipmentID        string `json:"shipment_id"`
	Operation         string `json:"operation"`
	AttachmentID      string `json:"attachment_id"`
	AttachmentStatus  string `json:"attachment_status"`
}

// NewDocumentAuthorityClient builds a redirect-safe client for the configured document base URL.
// token must be the dedicated DOCUMENT_OWNERSHIP_GATEWAY_TOKEN — never the shipment POD token.
func NewDocumentAuthorityClient(httpClient *http.Client, baseURL, ownershipToken string) *DocumentAuthorityClient {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultDocumentAuthTTL}
	}
	return &DocumentAuthorityClient{
		httpClient: httpClient,
		baseURL:    strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		token:      strings.TrimSpace(ownershipToken),
	}
}

func (c *DocumentAuthorityClient) ProveDocumentWrite(ctx context.Context, req DocumentWriteProofRequest) error {
	if c == nil || c.httpClient == nil || c.baseURL == "" || c.token == "" {
		return ErrDocumentResourceAuthorityUnavailable
	}
	tenantID := strings.TrimSpace(req.TenantID)
	companyID := strings.TrimSpace(req.CompanyID)
	documentID := strings.TrimSpace(req.DocumentID)
	operation := strings.TrimSpace(req.Operation)
	if _, err := uuid.Parse(tenantID); err != nil {
		return ErrDocumentResourceAuthorityDenied
	}
	if _, err := uuid.Parse(companyID); err != nil {
		return ErrDocumentResourceAuthorityDenied
	}
	if _, err := uuid.Parse(documentID); err != nil {
		return ErrDocumentResourceAuthorityDenied
	}
	if !ownershipOperationAllowed(operation) {
		return ErrDocumentResourceAuthorityDenied
	}

	finalize := operation == string(writeauthority.OpDocumentAttachmentFinalize)
	var attachmentID string
	if req.AttachmentID != nil {
		attachmentID = strings.TrimSpace(*req.AttachmentID)
	}
	if finalize {
		if attachmentID == "" {
			return ErrDocumentResourceAuthorityDenied
		}
		if _, err := uuid.Parse(attachmentID); err != nil {
			return ErrDocumentResourceAuthorityDenied
		}
	} else if attachmentID != "" {
		// attachment_id is finalize-only per A2B.
		return ErrDocumentResourceAuthorityDenied
	}

	q := url.Values{}
	q.Set("company_id", companyID)
	q.Set("operation", operation)
	if finalize {
		q.Set("attachment_id", attachmentID)
	}
	if req.DocumentVersionID != nil {
		versionID := strings.TrimSpace(*req.DocumentVersionID)
		if versionID == "" {
			return ErrDocumentResourceAuthorityDenied
		}
		if _, err := uuid.Parse(versionID); err != nil {
			return ErrDocumentResourceAuthorityDenied
		}
		q.Set("document_version_id", versionID)
	}
	var requestedShipment string
	if req.ShipmentID != nil {
		requestedShipment = strings.TrimSpace(*req.ShipmentID)
		if requestedShipment == "" {
			return ErrDocumentResourceAuthorityDenied
		}
		if _, err := uuid.Parse(requestedShipment); err != nil {
			return ErrDocumentResourceAuthorityDenied
		}
		q.Set("shipment_id", requestedShipment)
	}

	endpoint := fmt.Sprintf("%s/internal/v1/documents/%s/write-authority?%s",
		c.baseURL, url.PathEscape(documentID), q.Encode())
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ErrDocumentResourceAuthorityUnavailable
	}
	// Dedicated ownership token + verified JWT tenant. Never client identity headers.
	httpReq.Header.Set("X-Internal-Service-Token", c.token)
	httpReq.Header.Set("X-Internal-Service-Name", ownershipServiceName)
	httpReq.Header.Set("X-Tenant-ID", tenantID)

	resp, err := httpredirect.Do(c.httpClient, c.baseURL, httpReq)
	if err != nil {
		return ErrDocumentResourceAuthorityUnavailable
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDocumentAuthBody+1))
	if err != nil {
		return ErrDocumentResourceAuthorityUnavailable
	}
	if len(body) > maxDocumentAuthBody {
		return ErrDocumentResourceAuthorityUnavailable
	}

	switch resp.StatusCode {
	case http.StatusOK:
		// continue
	case http.StatusUnauthorized, http.StatusServiceUnavailable, http.StatusBadGateway, http.StatusGatewayTimeout:
		return ErrDocumentResourceAuthorityUnavailable
	case http.StatusForbidden, http.StatusConflict, http.StatusNotFound, http.StatusBadRequest:
		return ErrDocumentResourceAuthorityDenied
	default:
		if resp.StatusCode >= 500 {
			return ErrDocumentResourceAuthorityUnavailable
		}
		return ErrDocumentResourceAuthorityDenied
	}

	var payload documentOwnershipResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return ErrDocumentResourceAuthorityUnavailable
	}
	return c.validateOwnershipResponse(payload, tenantID, companyID, documentID, operation, attachmentID, requestedShipment, finalize)
}

func (c *DocumentAuthorityClient) validateOwnershipResponse(
	payload documentOwnershipResponse,
	tenantID, companyID, documentID, operation, attachmentID, requestedShipment string,
	finalize bool,
) error {
	if !strings.EqualFold(strings.TrimSpace(payload.Authority), documentOwnerAuthority) {
		return ErrDocumentResourceAuthorityDenied
	}
	if !uuidEqual(payload.DocumentID, documentID) ||
		!uuidEqual(payload.TenantID, tenantID) ||
		!uuidEqual(payload.OwnerCompanyID, companyID) {
		return ErrDocumentResourceAuthorityDenied
	}
	if strings.TrimSpace(payload.Operation) != operation {
		return ErrDocumentResourceAuthorityDenied
	}
	if strings.TrimSpace(payload.DocumentStatus) == "" {
		return ErrDocumentResourceAuthorityDenied
	}
	if finalize {
		if !uuidEqual(payload.AttachmentID, attachmentID) {
			return ErrDocumentResourceAuthorityDenied
		}
		if !strings.EqualFold(strings.TrimSpace(payload.AttachmentStatus), attachmentStatusDraft) {
			return ErrDocumentResourceAuthorityDenied
		}
	} else if strings.TrimSpace(payload.AttachmentID) != "" || strings.TrimSpace(payload.AttachmentStatus) != "" {
		return ErrDocumentResourceAuthorityDenied
	}
	if requestedShipment != "" {
		if !uuidEqual(payload.ShipmentID, requestedShipment) {
			return ErrDocumentResourceAuthorityDenied
		}
	}
	return nil
}

func ownershipOperationAllowed(operation string) bool {
	switch writeauthority.Operation(operation) {
	case writeauthority.OpDocumentFileUpload,
		writeauthority.OpDocumentAttachmentCreate,
		writeauthority.OpDocumentAttachmentFinalize,
		writeauthority.OpDocumentReadyForSigning,
		writeauthority.OpDocumentCancel,
		writeauthority.OpDocumentArchive:
		return true
	default:
		return false
	}
}
