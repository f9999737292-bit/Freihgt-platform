package writeauthority

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// GrantClaims is the WriteAuthorityGrant.v1 payload.
// resource_binding is stored as canonical JSON object bytes (sorted keys).
type GrantClaims struct {
	Issuer             string         `json:"iss"`
	Audience           string         `json:"aud"`
	KeyID              string         `json:"kid"`
	Subject            string         `json:"sub"`
	ActKind            string         `json:"act_kind"`
	ActService         string         `json:"act_service"`
	TenantID           string         `json:"tenant_id"`
	CompanyID          string         `json:"company_id"`
	Operation          Operation      `json:"operation"`
	ResourceType       ResourceType   `json:"resource_type"`
	ResourceID         *string        `json:"resource_id"`
	ResourceBinding    map[string]any `json:"resource_binding"`
	IssuedAt           int64          `json:"iat"`
	ExpiresAt          int64          `json:"exp"`
	JWTID              string         `json:"jti"`
	RequestBindingHash string         `json:"request_binding_hash"`
}

// Resource pin keys (must not collapse tenants/companies).
const (
	PinShipmentTenantID          = "SHIPMENT_TENANT_ID"
	PinOperatingTenantID         = "OPERATING_TENANT_ID"
	PinDocumentTenantID          = "DOCUMENT_TENANT_ID"
	PinSourceCarrierCompanyID    = "SOURCE_CARRIER_COMPANY_ID"
	PinOperatingCarrierCompanyID = "OPERATING_CARRIER_COMPANY_ID"
	PinShipmentID                = "shipment_id"
	PinExecutionID               = "execution_id"
	PinExecutionActionID         = "execution_action_id"
	PinExecutionStopID           = "execution_stop_id"
	PinCargoID                   = "cargo_id"
	PinDriverID                  = "driver_id"
	PinVehicleID                 = "vehicle_id"
	PinActionVersion             = "action_version"
	PinRevisionID                = "revision_id"
	PinRelationshipHeadID        = "relationship_head_id"
	PinRelationshipVersionID     = "relationship_version_id"
	PinRelatedEntityType         = "related_entity_type"
	PinRelatedEntityID           = "related_entity_id"
	PinOwnerCompanyID            = "owner_company_id"
	PinDocumentID                = "document_id"
	PinAttachmentID              = "attachment_id"
	PinUploadIntentID            = "upload_intent_id"
	PinContentSHA256             = "content_sha256"
	PinByteSize                  = "byte_size"
	PinMimeType                  = "mime_type"
	PinIdempotencyKey            = "idempotency_key"
)

func (c *GrantClaims) ValidateShape() error {
	if c == nil {
		return fmt.Errorf("%w: nil claims", ErrInvalidClaims)
	}
	if strings.TrimSpace(c.Issuer) == "" {
		return fmt.Errorf("%w: iss required", ErrInvalidClaims)
	}
	if c.Audience != Audience {
		return fmt.Errorf("%w: aud must be %s", ErrInvalidAudience, Audience)
	}
	if strings.TrimSpace(c.KeyID) == "" {
		return fmt.Errorf("%w: kid required", ErrInvalidClaims)
	}
	if _, err := uuid.Parse(c.Subject); err != nil {
		return fmt.Errorf("%w: sub must be uuid", ErrInvalidClaims)
	}
	if c.ActKind != ActKindUser && c.ActKind != ActKindService {
		return fmt.Errorf("%w: act_kind", ErrInvalidClaims)
	}
	if c.ActService != ActServiceGateway && c.ActService != ActServiceShipment {
		return fmt.Errorf("%w: act_service", ErrInvalidClaims)
	}
	if _, err := uuid.Parse(c.TenantID); err != nil {
		return fmt.Errorf("%w: tenant_id", ErrInvalidClaims)
	}
	if _, err := uuid.Parse(c.CompanyID); err != nil {
		return fmt.Errorf("%w: company_id", ErrInvalidClaims)
	}
	if !IsKnownOperation(c.Operation) {
		return fmt.Errorf("%w: unknown operation", ErrInvalidClaims)
	}
	if err := IssuerAllows(c.Issuer, c.Operation); err != nil {
		return err
	}
	if strings.TrimSpace(string(c.ResourceType)) == "" {
		return fmt.Errorf("%w: resource_type", ErrInvalidClaims)
	}
	if c.ResourceBinding == nil {
		return fmt.Errorf("%w: resource_binding required", ErrInvalidClaims)
	}
	if c.IssuedAt <= 0 || c.ExpiresAt <= 0 {
		return fmt.Errorf("%w: iat/exp required", ErrInvalidClaims)
	}
	if c.ExpiresAt < c.IssuedAt {
		return fmt.Errorf("%w: exp before iat", ErrInvalidClaims)
	}
	if c.ExpiresAt-c.IssuedAt > MaxTTLSeconds {
		return fmt.Errorf("%w", ErrTTLExceeded)
	}
	if _, err := uuid.Parse(c.JWTID); err != nil {
		return fmt.Errorf("%w: jti must be uuid", ErrInvalidClaims)
	}
	if len(c.RequestBindingHash) != 64 || !isHex(c.RequestBindingHash) {
		return fmt.Errorf("%w: request_binding_hash must be sha256 hex", ErrInvalidClaims)
	}
	if err := validateResourceBinding(c); err != nil {
		return err
	}
	return nil
}

func validateResourceBinding(c *GrantClaims) error {
	switch c.Operation {
	case OpDocumentCreate:
		if c.ResourceType != ResourceParentResource {
			return fmt.Errorf("%w: create requires parent_resource", ErrResourceBinding)
		}
		if c.ResourceID != nil && strings.TrimSpace(*c.ResourceID) != "" {
			return fmt.Errorf("%w: create must not bind client document id", ErrResourceBinding)
		}
		if typ, _ := c.ResourceBinding[PinRelatedEntityType].(string); typ != "SHIPMENT" {
			return fmt.Errorf("%w: create parent must be SHIPMENT", ErrResourceBinding)
		}
		if id, _ := c.ResourceBinding[PinRelatedEntityID].(string); strings.TrimSpace(id) == "" {
			return fmt.Errorf("%w: related_entity_id required", ErrResourceBinding)
		}
		if owner, _ := c.ResourceBinding[PinOwnerCompanyID].(string); owner != c.CompanyID {
			return fmt.Errorf("%w: owner_company_id must match company_id", ErrResourceBinding)
		}
	case OpDocumentAttachmentCreate, OpDocumentAttachmentFinalize:
		if c.ResourceID == nil || strings.TrimSpace(*c.ResourceID) == "" {
			return fmt.Errorf("%w: document resource_id required", ErrResourceBinding)
		}
		if _, ok := c.ResourceBinding[PinDocumentID]; !ok {
			return fmt.Errorf("%w: document_id pin required", ErrResourceBinding)
		}
		if c.Operation == OpDocumentAttachmentFinalize {
			if _, ok := c.ResourceBinding[PinAttachmentID]; !ok {
				return fmt.Errorf("%w: attachment_id required for finalize", ErrResourceBinding)
			}
		}
	case OpPODActionIntent, OpPODActionContent, OpPODActionComplete:
		if c.ResourceType != ResourceExecutionAction {
			return fmt.Errorf("%w: pod requires execution_action", ErrResourceBinding)
		}
		required := []string{
			PinShipmentID, PinShipmentTenantID, PinOperatingTenantID, PinDocumentTenantID,
			PinOperatingCarrierCompanyID, PinExecutionID, PinExecutionActionID,
			PinDriverID, PinVehicleID, PinActionVersion, PinRevisionID,
		}
		for _, k := range required {
			if _, ok := c.ResourceBinding[k]; !ok {
				return fmt.Errorf("%w: missing pin %s", ErrResourceBinding, k)
			}
		}
		if docTenant, _ := c.ResourceBinding[PinDocumentTenantID].(string); docTenant != c.TenantID {
			return fmt.Errorf("%w: DOCUMENT_TENANT_ID must equal grant tenant_id", ErrResourceBinding)
		}
		if opTenant, _ := c.ResourceBinding[PinOperatingTenantID].(string); opTenant != c.TenantID {
			return fmt.Errorf("%w: OPERATING_TENANT_ID must equal grant tenant_id", ErrResourceBinding)
		}
	}
	return nil
}

func (c *GrantClaims) ValidateTime(now time.Time, skew time.Duration) error {
	if skew < 0 {
		skew = 0
	}
	n := now.UTC().Unix()
	if c.IssuedAt-int64(skew.Seconds()) > n {
		return ErrNotYetValid
	}
	if c.ExpiresAt+int64(skew.Seconds()) < n {
		return ErrExpired
	}
	return nil
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}
