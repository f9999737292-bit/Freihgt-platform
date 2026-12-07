package podguard

import (
	"context"
	"errors"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	apperrors "github.com/freight-platform/billing-register-service/internal/platform/errors"
)

const (
	CodeEvidenceRequired       = "POD_EVIDENCE_REQUIRED"
	CodeRequirementUnknown     = "POD_REQUIREMENT_UNKNOWN"
	CodeEvidenceUnavailable    = "POD_EVIDENCE_UNAVAILABLE"
	CodeEvidenceMismatch       = "POD_EVIDENCE_MISMATCH"
	CodeLegacyDocumentRejected = "POD_LEGACY_DOCUMENT_REJECTED"
	CodeDocumentTypeMissing    = "POD_DOCUMENT_TYPE_MISSING"
	CodeDocumentTypeRejected   = "POD_DOCUMENT_TYPE_REJECTED"
	CodeRevisionStale          = "POD_REVISION_STALE"
	CodeUnauthorizedBilling    = "POD_BILLING_TENANT_UNAUTHORIZED"
	CodeMembershipChanged      = "POD_REGISTER_MEMBERSHIP_CHANGED"

	DecisionKnown   = "KNOWN"
	DecisionUnknown = "UNKNOWN"

	ActorBuyer   = "BUYER"
	ActorCarrier = "CARRIER"
)

// ErrUnavailable is returned by an evidence authority that cannot prove a read.
var ErrUnavailable = errors.New("pod evidence authority unavailable")

// Querier is the open billing transaction. A live reader must use this querier.
// It must not call HTTP and it must not acquire another pool connection.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Subject is the billing actor. Shipment and operating tenants come from the
// server-owned view and are not copied from this billing tenant.
type Subject struct {
	BillingActorTenant uuid.UUID
	ActorCompanyID     uuid.UUID
	ActorKind          string
}

// Authority loads server-owned POD decisions and completed evidence.
// Load may run before the write transaction. A second Load from Recheck runs
// on the open transaction's context. Production does not install a SQL reader.
type Authority interface {
	Load(ctx context.Context, subject Subject, shipmentID uuid.UUID) (ShipmentView, error)
}

// UnavailableAuthority fails closed. It does not read documents or transport tables,
// it does not call shipment_runtime, and it does not call another service.
type UnavailableAuthority struct{}

func (UnavailableAuthority) Load(context.Context, Subject, uuid.UUID) (ShipmentView, error) {
	return ShipmentView{}, ErrUnavailable
}

// ShipmentView is the server-owned execution picture for one shipment.
// ShipmentTenantID may differ from OperatingTenantID.
type ShipmentView struct {
	ExecutionBound    bool
	ExecutionID       uuid.UUID
	ShipmentTenantID  uuid.UUID
	OperatingTenantID uuid.UUID
	BuyerCompanyID    uuid.UUID
	CarrierCompanyID  uuid.UUID
	ActiveRevisionID  uuid.UUID
	RevisionActive    bool
	Actions           []ActionView
}

// ActionView is one DELIVERY action. PodRequired and DocumentType come from the
// latest requirement decision, never from the client.
type ActionView struct {
	ExecutionID        uuid.UUID
	ActionID           uuid.UUID
	StopID             uuid.UUID
	CargoID            uuid.UUID
	ShipmentID         uuid.UUID
	ShipmentTenantID   uuid.UUID
	OperatingTenantID  uuid.UUID
	RevisionID         uuid.UUID
	DecisionRevisionID uuid.UUID
	DecisionFound      bool
	DecisionState      string
	PodRequired        *bool
	DocumentType       string
	Evidence           EvidenceView
}

// EvidenceView is one completed documents.pod_delivery_action_evidence row.
// LegacyDocumentOnly marks a documents.documents POD, which is not evidence.
// DocumentTenantID must equal OperatingTenantID. ShipmentTenantID is independent.
type EvidenceView struct {
	Present            bool
	LegacyDocumentOnly bool
	IntentCompleted    bool
	DocumentDeleted    bool
	DocumentStatus     string
	OperatingTenantID  uuid.UUID
	DocumentTenantID   uuid.UUID
	ExecutionID        uuid.UUID
	ActionID           uuid.UUID
	StopID             uuid.UUID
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
func (g Gate) Admit(ctx context.Context, subject Subject, shipmentIDs []uuid.UUID) (Admission, error) {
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
		view, err := authority.Load(ctx, subject, shipmentID)
		if err != nil {
			return Admission{}, unavailable(err)
		}
		covered, evalErr := Evaluate(subject, shipmentID, view)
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
func Evaluate(subject Subject, shipmentID uuid.UUID, view ShipmentView) (covered bool, err error) {
	if !view.ExecutionBound {
		return false, nil
	}
	if err := authorizeBillingParty(subject, view); err != nil {
		return false, err
	}
	if !view.RevisionActive || view.ActiveRevisionID == uuid.Nil || view.ExecutionID == uuid.Nil {
		return false, stale()
	}
	if len(view.Actions) == 0 {
		return false, unknown()
	}
	mandatory := false
	for _, action := range view.Actions {
		if action.ShipmentID != shipmentID || action.ShipmentTenantID != view.ShipmentTenantID || action.OperatingTenantID != view.OperatingTenantID {
			return false, mismatch()
		}
		if action.ExecutionID != view.ExecutionID || action.RevisionID != view.ActiveRevisionID || action.DecisionRevisionID != view.ActiveRevisionID {
			return false, stale()
		}
		if !action.DecisionFound || action.DecisionState != DecisionKnown || action.PodRequired == nil {
			return false, unknown()
		}
		if !*action.PodRequired {
			continue
		}
		mandatory = true
		if action.DocumentType == "" {
			return false, documentTypeMissing()
		}
		if action.DocumentType != "POD" {
			return false, documentTypeRejected()
		}
		if err := matchEvidence(view, action); err != nil {
			return false, err
		}
	}
	return mandatory, nil
}

func authorizeBillingParty(subject Subject, view ShipmentView) error {
	if view.ShipmentTenantID == uuid.Nil || view.OperatingTenantID == uuid.Nil {
		return unknown()
	}
	switch subject.ActorKind {
	case ActorBuyer:
		if subject.ActorCompanyID != view.BuyerCompanyID || subject.BillingActorTenant != view.ShipmentTenantID {
			return unauthorizedBilling()
		}
	case ActorCarrier:
		if subject.ActorCompanyID != view.CarrierCompanyID || subject.BillingActorTenant != view.OperatingTenantID {
			return unauthorizedBilling()
		}
	default:
		return unauthorizedBilling()
	}
	return nil
}

func matchEvidence(view ShipmentView, action ActionView) error {
	ev := action.Evidence
	if ev.LegacyDocumentOnly {
		return legacyRejected()
	}
	if !ev.Present || !ev.IntentCompleted || ev.DocumentDeleted || terminalDocument(ev.DocumentStatus) {
		return required()
	}
	if ev.DocumentTenantID != ev.OperatingTenantID || ev.OperatingTenantID != action.OperatingTenantID || ev.DocumentTenantID != view.OperatingTenantID {
		return mismatch()
	}
	if ev.ShipmentTenantID != action.ShipmentTenantID || ev.ShipmentTenantID != view.ShipmentTenantID {
		return mismatch()
	}
	if ev.ShipmentID != action.ShipmentID || ev.ExecutionID != action.ExecutionID || ev.ActionID != action.ActionID || ev.StopID != action.StopID || ev.CargoID != action.CargoID {
		return mismatch()
	}
	return nil
}

func terminalDocument(status string) bool {
	switch status {
	case "CANCELLED", "ARCHIVED", "REJECTED":
		return true
	default:
		return false
	}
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

func documentTypeMissing() error {
	return apperrors.Validation("required POD document type is missing", map[string]any{"code": CodeDocumentTypeMissing})
}

func documentTypeRejected() error {
	return apperrors.Validation("required document type is not POD", map[string]any{"code": CodeDocumentTypeRejected})
}

func stale() error {
	return apperrors.Validation("POD revision is not the active revision", map[string]any{"code": CodeRevisionStale})
}

func unauthorizedBilling() error {
	return &apperrors.AppError{
		Code:    apperrors.CodeForbidden,
		Message: "billing tenant is not a party to this execution",
		Details: map[string]any{"code": CodeUnauthorizedBilling},
	}
}

type recheckFunc func(context.Context, Querier) error

type recheckKey struct{}
type shipmentSetKey struct{}
type boundShipmentKey struct{}
type querierKey struct{}

type shipmentSet struct {
	ids []uuid.UUID
}

// WithRecheck binds a second admission to the open billing transaction.
// The function must use the provided querier when it reads the database.
func WithRecheck(ctx context.Context, fn recheckFunc) context.Context {
	if fn == nil {
		return ctx
	}
	return context.WithValue(ctx, recheckKey{}, fn)
}

// Recheck runs the bound admission on the open billing transaction.
// A context without a recheck is a no-op so the legacy path stays unchanged.
func Recheck(ctx context.Context, q Querier) error {
	fn, _ := ctx.Value(recheckKey{}).(recheckFunc)
	if fn == nil {
		return nil
	}
	if q != nil {
		ctx = context.WithValue(ctx, querierKey{}, q)
	}
	return fn(ctx, q)
}

// QuerierFrom returns the open billing transaction when Recheck is running.
// A live reader must use it and must not acquire another pool connection.
func QuerierFrom(ctx context.Context) (Querier, bool) {
	q, ok := ctx.Value(querierKey{}).(Querier)
	return q, ok && q != nil
}

// WithShipmentSet binds the shipment membership that a register close verified.
func HasShipmentSet(ctx context.Context) bool {
	_, ok := ctx.Value(shipmentSetKey{}).(shipmentSet)
	return ok
}

func WithShipmentSet(ctx context.Context, ids []uuid.UUID) context.Context {
	copied := append([]uuid.UUID(nil), ids...)
	return context.WithValue(ctx, shipmentSetKey{}, shipmentSet{ids: copied})
}

// RequireShipmentSet rejects a close whose locked item shipments differ from
// the set admitted before the write transaction.
func RequireShipmentSet(ctx context.Context, actual []uuid.UUID) error {
	bound, ok := ctx.Value(shipmentSetKey{}).(shipmentSet)
	if !ok {
		return nil
	}
	if !sameUUIDs(bound.ids, actual) {
		return apperrors.Conflict("billing register shipments changed before close", map[string]any{"code": CodeMembershipChanged})
	}
	return nil
}

// WithBoundShipment binds the shipment admitted for this financial write.
func WithBoundShipment(ctx context.Context, shipmentID uuid.UUID) context.Context {
	return context.WithValue(ctx, boundShipmentKey{}, shipmentID)
}

// BoundShipment returns the shipment admitted for this write, when one was bound.
func BoundShipment(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(boundShipmentKey{}).(uuid.UUID)
	return id, ok && id != uuid.Nil
}

func sameUUIDs(left, right []uuid.UUID) bool {
	if len(left) != len(right) {
		return false
	}
	a := append([]uuid.UUID(nil), left...)
	b := append([]uuid.UUID(nil), right...)
	sort.Slice(a, func(i, j int) bool { return a[i].String() < a[j].String() })
	sort.Slice(b, func(i, j int) bool { return b[i].String() < b[j].String() })
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
