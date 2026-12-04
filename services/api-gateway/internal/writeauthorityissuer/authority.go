package writeauthorityissuer

import (
	"context"
	"errors"
)

// ErrResourceAuthorityUnavailable is returned when shipment/resource proof cannot be obtained.
var ErrResourceAuthorityUnavailable = errors.New("writeauthorityissuer: resource authority unavailable")

// ErrResourceAuthorityDenied is returned when the subject lacks authority on the resource.
var ErrResourceAuthorityDenied = errors.New("writeauthorityissuer: resource authority denied")

// ShipmentParentProof is the minimal create-parent proof required by R1 (C1 supplies full proof).
type ShipmentParentProof struct {
	ShipmentID string
	TenantID   string
	// PartyCompanyIDs are companies allowed to create documents for this shipment.
	PartyCompanyIDs []string
}

// ResourceAuthority verifies server-side resource facts for grant issuance.
// A1 ships a fail-closed UnavailableAuthority; C1 replaces with shipment proof client.
type ResourceAuthority interface {
	ProveShipmentParent(ctx context.Context, tenantID, shipmentID, companyID string) (ShipmentParentProof, error)
}

// UnavailableAuthority always fails closed (C1 pending).
type UnavailableAuthority struct{}

func (UnavailableAuthority) ProveShipmentParent(context.Context, string, string, string) (ShipmentParentProof, error) {
	return ShipmentParentProof{}, ErrResourceAuthorityUnavailable
}
