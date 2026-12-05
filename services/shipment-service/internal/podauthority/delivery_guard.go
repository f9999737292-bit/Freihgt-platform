package podauthority

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	DenialEvidenceRequired    = "POD_EVIDENCE_REQUIRED"
	DenialRequirementUnknown  = "POD_REQUIREMENT_UNKNOWN"
	DenialEvidenceUnavailable = "POD_EVIDENCE_UNAVAILABLE"
	DenialShipmentCancelled   = "POD_SHIPMENT_CANCELLED"
	DenialRevisionMismatch    = "POD_REVISION_MISMATCH"
)

// EvidenceSubject is the server-owned action a completed POD evidence row must match.
// An upload intent, a loose file, or a row for another tenant, execution, action, or cargo does not match.
type EvidenceSubject struct {
	OperatingTenantID uuid.UUID
	ExecutionID       uuid.UUID
	ExecutionActionID uuid.UUID
	ShipmentID        uuid.UUID
	ShipmentTenantID  uuid.UUID
	CargoID           uuid.UUID
}

// EvidenceAuthority reports whether a completed execution-bound POD evidence row exists.
// It must not be called while the caller is waiting on an unbounded external request inside a held transaction.
type EvidenceAuthority interface {
	CompletedEvidence(ctx context.Context, subject EvidenceSubject) (bool, error)
}

// UnavailableEvidenceAuthority fails closed. It does not read documents.* or call another service.
type UnavailableEvidenceAuthority struct{}

func (UnavailableEvidenceAuthority) CompletedEvidence(context.Context, EvidenceSubject) (bool, error) {
	return false, ErrUnavailable
}

// RequirementFact is the latest server-owned pod requirement decision for one action.
// A missing row stays Found=false and is never treated as pod_required=false.
type RequirementFact struct {
	Found        bool
	State        string
	PodRequired  *bool
	DocumentType string
	RevisionID   *uuid.UUID
	ExecutionID  uuid.UUID
	StopID       uuid.UUID
	ShipmentID   uuid.UUID
	CargoID      uuid.UUID
}

// DeliverySubject is the action about to be confirmed.
type DeliverySubject struct {
	OperatingTenantID uuid.UUID
	ExecutionID       uuid.UUID
	ActiveRevisionID  uuid.UUID
	ActionID          uuid.UUID
	StopID            uuid.UUID
	ShipmentID        uuid.UUID
	ShipmentTenantID  uuid.UUID
	CargoID           uuid.UUID
	ShipmentStatus    string
}

// CompletionDenial returns an empty string when the existing delivery state machine may continue.
// UNKNOWN and a missing decision fail closed. Required=false keeps the current delivery sequence.
func CompletionDenial(decision RequirementFact, subject DeliverySubject, evidencePresent bool, evidenceErr error) string {
	if subject.ShipmentStatus == "CANCELLED" {
		return DenialShipmentCancelled
	}
	if !decision.Found || decision.State != "KNOWN" || decision.PodRequired == nil {
		return DenialRequirementUnknown
	}
	if decision.ExecutionID != subject.ExecutionID || decision.StopID != subject.StopID || decision.ShipmentID != subject.ShipmentID || decision.CargoID != subject.CargoID {
		return DenialRequirementUnknown
	}
	if decision.RevisionID == nil || *decision.RevisionID != subject.ActiveRevisionID {
		return DenialRevisionMismatch
	}
	if !*decision.PodRequired {
		return ""
	}
	if decision.DocumentType != "POD" {
		return DenialRequirementUnknown
	}
	if evidenceErr != nil {
		return DenialEvidenceUnavailable
	}
	if !evidencePresent {
		return DenialEvidenceRequired
	}
	return ""
}

type querierKey struct{}

// Querier is the open command transaction. Evidence readers must use it instead of a second connection or an HTTP call.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// ContextWithQuerier attaches the command transaction so an evidence reader can reuse it.
func ContextWithQuerier(ctx context.Context, querier Querier) context.Context {
	if querier == nil {
		return ctx
	}
	return context.WithValue(ctx, querierKey{}, querier)
}

func QuerierFrom(ctx context.Context) (Querier, bool) {
	querier, ok := ctx.Value(querierKey{}).(Querier)
	return querier, ok && querier != nil
}
