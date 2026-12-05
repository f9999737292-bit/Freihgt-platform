package podauthority

import (
	"time"

	"github.com/google/uuid"
)

const (
	actionDelivery  = "DELIVERY"
	actionPending   = "PENDING"
	revisionActive  = "ACTIVE"
	partyActive     = "ACTIVE"
	statusCancelled = "CANCELLED"
)

// ActionFacts are server-owned rows. Callers cannot supply these values.
type ActionFacts struct {
	ShipmentID             uuid.UUID
	ShipmentTenantID       uuid.UUID
	ShipmentStatus         string
	ShipmentDeleted        bool
	ShipperCompanyID       uuid.UUID
	ConsigneeCompanyID     uuid.UUID
	SourceCarrierCompanyID *uuid.UUID
	ExecutionID            uuid.UUID
	OperatingTenantID      uuid.UUID
	OperatingCarrierID     uuid.UUID
	ExecutionDriverID      *uuid.UUID
	ExecutionVehicleID     *uuid.UUID
	RevisionID             uuid.UUID
	RevisionStatus         string
	ActionID               uuid.UUID
	ExecutionStopID        uuid.UUID
	ActionShipmentID       uuid.UUID
	ActionShipmentTenantID uuid.UUID
	CargoID                uuid.UUID
	ActionType             string
	ActionStatus           string
	ActionVersion          int
	ActiveSlotMatches      bool
	ActionOnActiveRevision bool
	RelationshipID         *uuid.UUID
	RelationshipVersionID  *uuid.UUID
	PinOperatingCarrierID  *uuid.UUID
	PinSourceCarrierID     *uuid.UUID
	RelationshipStatus     string
	HeadVersionID          *uuid.UUID
	DriverRowID            *uuid.UUID
	DriverTenantID         *uuid.UUID
	DriverCarrierID        *uuid.UUID
	DriverStatus           string
	DriverDeleted          bool
	VehicleRowID           *uuid.UUID
	VehicleTenantID        *uuid.UUID
	VehicleCarrierID       *uuid.UUID
	VehicleStatus          string
	VehicleDeleted         bool
}

// Proof is an eligible execution-bound POD resource pin set.
// Document tenant is the operating tenant. The shipment tenant may differ.
type Proof struct {
	ShipmentID                uuid.UUID `json:"shipment_id"`
	ShipmentTenantID          uuid.UUID `json:"SHIPMENT_TENANT_ID"`
	OperatingTenantID         uuid.UUID `json:"OPERATING_TENANT_ID"`
	DocumentTenantID          uuid.UUID `json:"DOCUMENT_TENANT_ID"`
	SourceCarrierCompanyID    uuid.UUID `json:"SOURCE_CARRIER_COMPANY_ID"`
	OperatingCarrierCompanyID uuid.UUID `json:"OPERATING_CARRIER_COMPANY_ID"`
	ExecutionID               uuid.UUID `json:"execution_id"`
	ExecutionActionID         uuid.UUID `json:"execution_action_id"`
	ExecutionStopID           uuid.UUID `json:"execution_stop_id"`
	CargoID                   uuid.UUID `json:"cargo_id"`
	DriverID                  uuid.UUID `json:"driver_id"`
	VehicleID                 uuid.UUID `json:"vehicle_id"`
	ActionVersion             int       `json:"action_version"`
	RevisionID                uuid.UUID `json:"revision_id"`
	RelationshipHeadID        uuid.UUID `json:"relationship_head_id"`
	RelationshipVersionID     uuid.UUID `json:"relationship_version_id"`
}

// ParentProof is the create-parent shipment fact for a future gateway client.
// It is not a POD authority proof.
type ParentProof struct {
	ShipmentID      uuid.UUID   `json:"shipment_id"`
	TenantID        uuid.UUID   `json:"tenant_id"`
	PartyCompanyIDs []uuid.UUID `json:"party_company_ids"`
	ShipmentStatus  string      `json:"shipment_status"`
	Authority       string      `json:"authority"`
}

type ParentFacts struct {
	ShipmentID         uuid.UUID
	TenantID           uuid.UUID
	Status             string
	Deleted            bool
	ShipperCompanyID   uuid.UUID
	ConsigneeCompanyID uuid.UUID
	CarrierCompanyID   *uuid.UUID
}

func evaluate(f ActionFacts) (Proof, error) {
	if f.ActionShipmentID != f.ShipmentID || f.ActionShipmentTenantID != f.ShipmentTenantID {
		return Proof{}, deny(ReasonAuthorityDenied)
	}
	if f.ActionType != actionDelivery || f.ActionStatus != actionPending || f.ActionVersion < 1 {
		return Proof{}, deny(ReasonActionIneligible)
	}
	if f.RevisionStatus != revisionActive || !f.ActionOnActiveRevision || f.RevisionID == uuid.Nil {
		return Proof{}, deny(ReasonRevisionInactive)
	}
	if !f.ActiveSlotMatches {
		return Proof{}, deny(ReasonAuthorityDenied)
	}
	if f.ShipmentDeleted || f.ShipmentStatus == statusCancelled {
		return Proof{}, deny(ReasonShipmentCancelled)
	}
	if f.SourceCarrierCompanyID == nil || *f.SourceCarrierCompanyID == uuid.Nil || f.OperatingCarrierID == uuid.Nil {
		return Proof{}, deny(ReasonCarrierMissing)
	}
	if f.RelationshipID == nil || f.PinOperatingCarrierID == nil || f.PinSourceCarrierID == nil {
		return Proof{}, deny(ReasonCarrierMissing)
	}
	if *f.PinOperatingCarrierID != f.OperatingCarrierID || *f.PinSourceCarrierID != *f.SourceCarrierCompanyID {
		return Proof{}, deny(ReasonCarrierMissing)
	}
	if f.RelationshipStatus != partyActive {
		return Proof{}, deny(ReasonRelationshipRevoked)
	}
	if f.RelationshipVersionID == nil || f.HeadVersionID == nil || *f.RelationshipVersionID != *f.HeadVersionID {
		return Proof{}, deny(ReasonRelationshipVersionStale)
	}
	if !partyOK(f.ExecutionDriverID, f.DriverRowID, f.DriverTenantID, f.DriverCarrierID, f.DriverStatus, f.DriverDeleted, f.OperatingTenantID, f.OperatingCarrierID) {
		return Proof{}, deny(ReasonDriverMissing)
	}
	if !partyOK(f.ExecutionVehicleID, f.VehicleRowID, f.VehicleTenantID, f.VehicleCarrierID, f.VehicleStatus, f.VehicleDeleted, f.OperatingTenantID, f.OperatingCarrierID) {
		return Proof{}, deny(ReasonVehicleMissing)
	}
	return Proof{
		ShipmentID:                f.ShipmentID,
		ShipmentTenantID:          f.ShipmentTenantID,
		OperatingTenantID:         f.OperatingTenantID,
		DocumentTenantID:          f.OperatingTenantID,
		SourceCarrierCompanyID:    *f.SourceCarrierCompanyID,
		OperatingCarrierCompanyID: f.OperatingCarrierID,
		ExecutionID:               f.ExecutionID,
		ExecutionActionID:         f.ActionID,
		ExecutionStopID:           f.ExecutionStopID,
		CargoID:                   f.CargoID,
		DriverID:                  *f.ExecutionDriverID,
		VehicleID:                 *f.ExecutionVehicleID,
		ActionVersion:             f.ActionVersion,
		RevisionID:                f.RevisionID,
		RelationshipHeadID:        *f.RelationshipID,
		RelationshipVersionID:     *f.RelationshipVersionID,
	}, nil
}

func partyOK(assigned, row, tenant, carrier *uuid.UUID, status string, deleted bool, operatingTenant, operatingCarrier uuid.UUID) bool {
	if assigned == nil || *assigned == uuid.Nil || row == nil || *row != *assigned {
		return false
	}
	if deleted || status != partyActive || tenant == nil || carrier == nil {
		return false
	}
	return *tenant == operatingTenant && *carrier == operatingCarrier
}

func evaluateParent(f ParentFacts, companyID uuid.UUID) (ParentProof, error) {
	if f.ShipmentID == uuid.Nil || f.Deleted {
		return ParentProof{}, deny(ReasonAuthorityDenied)
	}
	if f.Status == statusCancelled {
		return ParentProof{}, deny(ReasonShipmentCancelled)
	}
	parties := []uuid.UUID{f.ShipperCompanyID, f.ConsigneeCompanyID}
	if f.CarrierCompanyID != nil && *f.CarrierCompanyID != uuid.Nil {
		parties = append(parties, *f.CarrierCompanyID)
	}
	matched := false
	for _, id := range parties {
		if id == companyID {
			matched = true
			break
		}
	}
	if companyID == uuid.Nil || !matched {
		return ParentProof{}, deny(ReasonAuthorityDenied)
	}
	return ParentProof{
		ShipmentID:      f.ShipmentID,
		TenantID:        f.TenantID,
		PartyCompanyIDs: parties,
		ShipmentStatus:  f.Status,
		Authority:       "parent_shipment",
	}, nil
}

// FinancialCloseoutAllowed is the mandatory-POD predicate.
// Evidence must be a row in documents.pod_delivery_action_evidence.
// A legacy upload intent is not evidence. This function does not change shipment status.
func FinancialCloseoutAllowed(podRequired, evidencePresent bool) bool {
	if !podRequired {
		return true
	}
	return evidencePresent
}

// DeliveryConfirmConflictClock marks the known execution-confirm behaviour:
// confirming a DELIVERY action sets it COMPLETED while R1 grants require PENDING.
// The timestamp argument is unused; it keeps the predicate free of a second clock source.
func DeliveryConfirmConflictClock(_ time.Time) string {
	return "existing_confirm_completes_pending_delivery_action"
}
