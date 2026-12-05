package writeauthorityissuer

import (
	"context"
	"errors"
)

// ErrResourceAuthorityUnavailable is returned when shipment/resource proof cannot be obtained.
var ErrResourceAuthorityUnavailable = errors.New("writeauthorityissuer: resource authority unavailable")

// ErrResourceAuthorityDenied is returned when the subject lacks authority on the resource.
var ErrResourceAuthorityDenied = errors.New("writeauthorityissuer: resource authority denied")

// ErrDocumentResourceAuthorityUnavailable means gateway-side document/attachment ownership
// proof is not available. Non-create document writes stay fail-closed until that client exists.
var ErrDocumentResourceAuthorityUnavailable = errors.New("writeauthorityissuer: document resource authority unavailable")

// ShipmentParentProof is the create-parent proof required by R1 / C1 handoff.
type ShipmentParentProof struct {
	ShipmentID      string
	TenantID        string
	PartyCompanyIDs []string
	ShipmentStatus  string
	Authority       string
}

// ResourceAuthority verifies server-side shipment parent facts for document.create.
type ResourceAuthority interface {
	ProveShipmentParent(ctx context.Context, tenantID, shipmentID, companyID string) (ShipmentParentProof, error)
}

// DocumentResourceAuthority verifies ownership facts for existing document/attachment mutations.
// A2A does not ship a document-service ownership client; UnavailableDocumentAuthority fail-closes.
type DocumentResourceAuthority interface {
	ProveDocumentWrite(ctx context.Context, tenantID, companyID, documentID string, attachmentID *string) error
}

// UnavailableAuthority always fails closed for shipment parent proof.
type UnavailableAuthority struct{}

func (UnavailableAuthority) ProveShipmentParent(context.Context, string, string, string) (ShipmentParentProof, error) {
	return ShipmentParentProof{}, ErrResourceAuthorityUnavailable
}

// UnavailableDocumentAuthority fails closed for non-create document resource proof.
type UnavailableDocumentAuthority struct{}

func (UnavailableDocumentAuthority) ProveDocumentWrite(context.Context, string, string, string, *string) error {
	return ErrDocumentResourceAuthorityUnavailable
}
