package podguard

import (
	"context"
	"errors"

	"github.com/google/uuid"

	apperrors "github.com/freight-platform/billing-register-service/internal/platform/errors"
)

const (
	CodeEvidenceRequired       = "POD_EVIDENCE_REQUIRED"
	CodeRequirementUnknown     = "POD_REQUIREMENT_UNKNOWN"
	CodeEvidenceUnavailable    = "POD_EVIDENCE_UNAVAILABLE"
	CodeEvidenceMismatch       = "POD_EVIDENCE_MISMATCH"
	CodeLegacyDocumentRejected = "POD_LEGACY_DOCUMENT_REJECTED"

	DecisionKnown   = "KNOWN"
	DecisionUnknown = "UNKNOWN"
)

// ErrUnavailable is returned by an evidence authority that cannot prove a read.
var ErrUnavailable = errors.New("pod evidence authority unavailable")

// Authority loads server-owned POD decisions and completed evidence.
// Load runs before a billing write transaction. It must not be called while
// that transaction holds locks, and it must not take another pool connection
// from inside the write transaction. Client pod_required is not an input.
type Authority interface {
	Load(ctx context.Context, tenantID, shipmentID uuid.UUID) (ShipmentView, error)
}

// UnavailableAuthority fails closed. It does not read documents or transport tables
// and it does not call another service.
type UnavailableAuthority struct{}

func (UnavailableAuthority) Load(context.Context, uuid.UUID, uuid.UUID) (ShipmentView, error) {
	return ShipmentView{}, ErrUnavailable
}

// ShipmentView is the server-owned execution picture for one shipment.
// ExecutionBound false means the shipment is outside the protected flow.
type ShipmentView struct {
	ExecutionBound bool
	Actions        []ActionView
}

// ActionView is one DELIVERY action. PodRequired comes from the latest
// requirement decision, never from the client.
type ActionView struct {
	ExecutionID       uuid.UUID
	ActionID          uuid.UUID
	StopID            uuid.UUID
	CargoID           uuid.UUID
	ShipmentID        uuid.UUID
	ShipmentTenantID  uuid.UUID
	OperatingTenantID uuid.UUID
	DecisionFound     bool
	DecisionState     string
	PodRequired       *bool
	DocumentType      string
	Evidence          EvidenceView
}

// EvidenceView is one completed documents.pod_delivery_action_evidence row.
// LegacyDocumentOnly marks a documents.documents POD, which is not evidence.
type EvidenceView struct {
	Present            bool
	LegacyDocumentOnly bool
	OperatingTenantID  uuid.UUID
	DocumentTenantID   uuid.UUID
	ExecutionID        uuid.UUID
	ActionID           uuid.UUID
	ShipmentID         uuid.UUID
	ShipmentTenantID   uuid.UUID
	CargoID            uuid.UUID
}

// Gate admits financial writes. The zero value is disabled and preserves the
// legacy billing checks.
type Gate struct {
	enabled   bool
	authority Authority
}

func (g Gate) Enabled() bool { return g.enabled }

// ProductionGate leaves the gate off unless the process flag is set.
// A set flag still has no live reader: every protected admission fails closed.
func ProductionGate(enabled bool) Gate {
	if !enabled {
		return Gate{}
	}
	return NewGate(UnavailableAuthority{})
}

// NewGate enables the protected flow with the supplied authority.
func NewGate(authority Authority) Gate {
	if authority == nil {
		authority = UnavailableAuthority{}
	}
	return Gate{enabled: true, authority: authority}
}

// Admission records shipments whose mandatory evidence replaces the legacy
// documents.documents POD check. Optional and non-execution shipments are
// admitted without that replacement.
type Admission struct {
	covers map[uuid.UUID]struct{}
}

func (a Admission) Covers(shipmentID uuid.UUID) bool {
	_, ok := a.covers[shipmentID]
	return ok
}

// Admit checks every shipment before the caller opens a billing write transaction.
// A disabled gate returns an empty admission and does not call the authority.
func (g Gate) Admit(ctx context.Context, tenantID uuid.UUID, shipmentIDs []uuid.UUID) (Admission, error) {
	if !g.enabled {
		return Admission{}, nil
	}
	authority := g.authority
	if authority == nil {
		authority = UnavailableAuthority{}
	}
	admission := Admission{covers: map[uuid.UUID]struct{}{}}
	seen := map[uuid.UUID]struct{}{}
	for _, shipmentID := range shipmentIDs {
		if shipmentID == uuid.Nil {
			return Admission{}, apperrors.Validation("shipment_id is required", map[string]any{"field": "shipment_id"})
		}
		if _, ok := seen[shipmentID]; ok {
			continue
		}
		seen[shipmentID] = struct{}{}
		view, err := authority.Load(ctx, tenantID, shipmentID)
		if err != nil {
			return Admission{}, unavailable(err)
		}
		covered, evalErr := Evaluate(tenantID, shipmentID, view)
		if evalErr != nil {
			return Admission{}, evalErr
		}
		if covered {
			admission.covers[shipmentID] = struct{}{}
		}
	}
	return admission, nil
}

// Evaluate applies the protected execution-bound contract.
// covered is true only when at least one action is mandatory and every mandatory
// action has matching completed evidence.
func Evaluate(tenantID, shipmentID uuid.UUID, view ShipmentView) (covered bool, err error) {
	if !view.ExecutionBound {
		return false, nil
	}
	if len(view.Actions) == 0 {
		return false, unknown()
	}
	mandatory := false
	for _, action := range view.Actions {
		if action.OperatingTenantID != tenantID || action.ShipmentTenantID != tenantID || action.ShipmentID != shipmentID {
			return false, mismatch()
		}
		if !action.DecisionFound || action.DecisionState != DecisionKnown || action.PodRequired == nil {
			return false, unknown()
		}
		if !*action.PodRequired {
			continue
		}
		mandatory = true
		if action.DocumentType != "" && action.DocumentType != "POD" {
			return false, required()
		}
		if err := matchEvidence(tenantID, shipmentID, action); err != nil {
			return false, err
		}
	}
	return mandatory, nil
}

func matchEvidence(tenantID, shipmentID uuid.UUID, action ActionView) error {
	ev := action.Evidence
	if ev.LegacyDocumentOnly {
		return legacyRejected()
	}
	if !ev.Present {
		return required()
	}
	if ev.OperatingTenantID != tenantID || ev.DocumentTenantID != tenantID || ev.ShipmentTenantID != tenantID {
		return mismatch()
	}
	if ev.DocumentTenantID != ev.OperatingTenantID {
		return mismatch()
	}
	if ev.ShipmentID != shipmentID || ev.ExecutionID != action.ExecutionID || ev.ActionID != action.ActionID || ev.CargoID != action.CargoID {
		return mismatch()
	}
	return nil
}

func unavailable(err error) error {
	return &apperrors.AppError{
		Code:    apperrors.CodeUnavailable,
		Message: "POD evidence authority is unavailable",
		Details: map[string]any{"code": CodeEvidenceUnavailable},
		Err:     err,
	}
}

func unknown() error {
	return apperrors.Validation("POD requirement is unknown", map[string]any{"code": CodeRequirementUnknown})
}

func required() error {
	return apperrors.Validation("completed POD evidence is required", map[string]any{"code": CodeEvidenceRequired})
}

func mismatch() error {
	return apperrors.Validation("completed POD evidence does not match this shipment", map[string]any{"code": CodeEvidenceMismatch})
}

func legacyRejected() error {
	return apperrors.Validation("legacy POD document cannot satisfy the protected flow", map[string]any{"code": CodeLegacyDocumentRejected})
}
