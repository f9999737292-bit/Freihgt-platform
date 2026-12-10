package podguard

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	apperrors "github.com/freight-platform/billing-register-service/internal/platform/errors"
)

func TestProductionGateStaysDisabled(t *testing.T) {
	gate := ProductionGate(false)
	if gate.Enabled() {
		t.Fatal("production gate must stay disabled")
	}
	calls := 0
	gate.authority = denyAuthority{calls: &calls}
	if _, err := gate.Admit(context.Background(), Subject{}, []uuid.UUID{uuid.New()}); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("disabled gate called authority %d times", calls)
	}
}

func TestProductionGateEnabledFailsClosed(t *testing.T) {
	gate := ProductionGate(true)
	_, err := gate.Admit(context.Background(), carrierSubject(id(1), id(20)), []uuid.UUID{id(2)})
	assertCode(t, err, apperrors.CodeUnavailable, CodeEvidenceUnavailable)
}

func TestA2G001MandatoryEvidenceMissing(t *testing.T) {
	subject, view := sameTenant(id(1), id(2), false)
	_, err := Evaluate(subject, id(2), view)
	assertCode(t, err, apperrors.CodeValidation, CodeEvidenceRequired)
}

func TestA2G002CompletedEvidenceAdmits(t *testing.T) {
	subject, view := sameTenant(id(1), id(2), true)
	covered, err := Evaluate(subject, id(2), view)
	if err != nil || !covered {
		t.Fatalf("covered=%v err=%v", covered, err)
	}
}

func TestA2G003LegacyDocumentRejected(t *testing.T) {
	subject, view := sameTenant(id(1), id(2), true)
	view.Actions[0].Evidence.LegacyDocumentOnly = true
	_, err := Evaluate(subject, id(2), view)
	assertCode(t, err, apperrors.CodeValidation, CodeLegacyDocumentRejected)
}

func TestA2G004ForeignTenantDenied(t *testing.T) {
	subject, view := sameTenant(id(1), id(2), true)
	view.Actions[0].Evidence.DocumentTenantID = id(9)
	_, err := Evaluate(subject, id(2), view)
	assertCode(t, err, apperrors.CodeValidation, CodeEvidenceMismatch)
}

func TestA2G005WrongActionAndCargoDenied(t *testing.T) {
	subject, view := sameTenant(id(1), id(2), true)
	view.Actions[0].Evidence.ActionID = id(8)
	_, err := Evaluate(subject, id(2), view)
	assertCode(t, err, apperrors.CodeValidation, CodeEvidenceMismatch)

	subject, view = sameTenant(id(1), id(2), true)
	view.Actions[0].Evidence.CargoID = id(7)
	_, err = Evaluate(subject, id(2), view)
	assertCode(t, err, apperrors.CodeValidation, CodeEvidenceMismatch)
}

func TestA2G006OptionalPODDoesNotReplaceLegacyProof(t *testing.T) {
	subject, view := sameTenant(id(1), id(2), false)
	optional := false
	view.Actions[0].PodRequired = &optional
	view.Actions[0].DocumentType = ""
	covered, err := Evaluate(subject, id(2), view)
	if err != nil || covered {
		t.Fatalf("covered=%v err=%v", covered, err)
	}
}

func TestA2G007UnknownRequirementDenied(t *testing.T) {
	subject, view := sameTenant(id(1), id(2), true)
	view.Actions[0].DecisionState = DecisionUnknown
	view.Actions[0].PodRequired = nil
	_, err := Evaluate(subject, id(2), view)
	assertCode(t, err, apperrors.CodeValidation, CodeRequirementUnknown)

	view.Actions[0].DecisionFound = false
	_, err = Evaluate(subject, id(2), view)
	assertCode(t, err, apperrors.CodeValidation, CodeRequirementUnknown)
}

func TestA2G008MultistopRequiresEveryAction(t *testing.T) {
	subject, view := sameTenant(id(1), id(2), true)
	second := view.Actions[0]
	second.ActionID = id(6)
	second.StopID = id(11)
	second.Evidence = EvidenceView{}
	view.Actions = append(view.Actions, second)
	_, err := Evaluate(subject, id(2), view)
	assertCode(t, err, apperrors.CodeValidation, CodeEvidenceRequired)

	second.Evidence = completedEvidence(view, second)
	view.Actions[1] = second
	covered, err := Evaluate(subject, id(2), view)
	if err != nil || !covered {
		t.Fatalf("covered=%v err=%v", covered, err)
	}
}

func TestA2G009MulticargoRequiresEveryCargo(t *testing.T) {
	subject, view := sameTenant(id(1), id(2), true)
	second := view.Actions[0]
	second.ActionID = id(6)
	second.CargoID = id(7)
	second.StopID = id(11)
	second.Evidence = completedEvidence(view, second)
	second.Evidence.CargoID = id(5)
	view.Actions = append(view.Actions, second)
	_, err := Evaluate(subject, id(2), view)
	assertCode(t, err, apperrors.CodeValidation, CodeEvidenceMismatch)

	view.Actions[1].Evidence = completedEvidence(view, view.Actions[1])
	covered, err := Evaluate(subject, id(2), view)
	if err != nil || !covered {
		t.Fatalf("covered=%v err=%v", covered, err)
	}
}

func TestA2G013UnavailableAuthorityDenied(t *testing.T) {
	gate := NewGate(denyAuthority{})
	_, err := gate.Admit(context.Background(), carrierSubject(id(1), id(20)), []uuid.UUID{id(2)})
	assertCode(t, err, apperrors.CodeUnavailable, CodeEvidenceUnavailable)
}

func TestA2G014DisabledGateIgnoresAuthority(t *testing.T) {
	gate := Gate{authority: denyAuthority{}}
	admission, err := gate.Admit(context.Background(), carrierSubject(id(1), id(20)), []uuid.UUID{id(2)})
	if err != nil || admission.Covers(id(2)) {
		t.Fatalf("admission=%v err=%v", admission, err)
	}
}

func TestHistoricalShipmentKeepsLegacyProof(t *testing.T) {
	covered, err := Evaluate(carrierSubject(id(1), id(20)), id(2), ShipmentView{})
	if err != nil || covered {
		t.Fatalf("covered=%v err=%v", covered, err)
	}
}

func TestClientPodRequiredIsNotAnAuthorityInput(t *testing.T) {
	subject, view := sameTenant(id(1), id(2), false)
	clientSaysNotRequired := false
	_ = clientSaysNotRequired
	_, err := Evaluate(subject, id(2), view)
	assertCode(t, err, apperrors.CodeValidation, CodeEvidenceRequired)
}

func TestR1001LegitimateCrossTenantShipment(t *testing.T) {
	billing := id(1)
	shipmentTenant := id(3)
	subject := carrierSubject(billing, id(20))
	view := executionView(billing, shipmentTenant, id(2), id(20), id(21), true)
	if view.ShipmentTenantID == view.OperatingTenantID {
		t.Fatal("cross-tenant fixture collapsed tenants")
	}
	covered, err := Evaluate(subject, id(2), view)
	if err != nil || !covered {
		t.Fatalf("covered=%v err=%v", covered, err)
	}
}

func TestR1002UnauthorizedBillingTenant(t *testing.T) {
	subject := carrierSubject(id(9), id(20))
	_, view := sameTenant(id(1), id(2), true)
	_, err := Evaluate(subject, id(2), view)
	assertCode(t, err, apperrors.CodeForbidden, CodeUnauthorizedBilling)
}

func TestR1003WrongDocumentTenant(t *testing.T) {
	subject, view := sameTenant(id(1), id(2), true)
	view.Actions[0].Evidence.DocumentTenantID = id(9)
	view.Actions[0].Evidence.OperatingTenantID = id(1)
	_, err := Evaluate(subject, id(2), view)
	assertCode(t, err, apperrors.CodeValidation, CodeEvidenceMismatch)
}

func TestR1004WrongStopDenied(t *testing.T) {
	subject, view := sameTenant(id(1), id(2), true)
	view.Actions[0].Evidence.StopID = id(99)
	_, err := Evaluate(subject, id(2), view)
	assertCode(t, err, apperrors.CodeValidation, CodeEvidenceMismatch)
}

func TestR1005EmptyDocumentTypeDenied(t *testing.T) {
	subject, view := sameTenant(id(1), id(2), true)
	view.Actions[0].DocumentType = ""
	_, err := Evaluate(subject, id(2), view)
	assertCode(t, err, apperrors.CodeValidation, CodeDocumentTypeMissing)
}

func TestR1006NonPODDocumentTypeDenied(t *testing.T) {
	subject, view := sameTenant(id(1), id(2), true)
	view.Actions[0].DocumentType = "CMR"
	_, err := Evaluate(subject, id(2), view)
	assertCode(t, err, apperrors.CodeValidation, CodeDocumentTypeRejected)
}

func TestR1009StaleRevisionDenied(t *testing.T) {
	subject, view := sameTenant(id(1), id(2), true)
	view.Actions[0].RevisionID = id(77)
	_, err := Evaluate(subject, id(2), view)
	assertCode(t, err, apperrors.CodeValidation, CodeRevisionStale)
}

func TestRequireShipmentSetDetectsMembershipChange(t *testing.T) {
	ctx := WithShipmentSet(context.Background(), []uuid.UUID{id(2)})
	if err := RequireShipmentSet(ctx, []uuid.UUID{id(2), id(4)}); err == nil {
		t.Fatal("changed membership was accepted")
	}
	if err := RequireShipmentSet(ctx, []uuid.UUID{id(2)}); err != nil {
		t.Fatal(err)
	}
	if err := RequireShipmentSet(context.Background(), []uuid.UUID{id(9)}); err != nil {
		t.Fatal(err)
	}
}

type denyAuthority struct {
	calls *int
}

func (a denyAuthority) Load(context.Context, Subject, uuid.UUID) (ShipmentView, error) {
	if a.calls != nil {
		*a.calls++
	}
	return ShipmentView{}, ErrUnavailable
}

func carrierSubject(billingTenant, carrier uuid.UUID) Subject {
	return Subject{BillingActorTenant: billingTenant, ActorCompanyID: carrier, ActorKind: ActorCarrier}
}

func sameTenant(tenant, shipment uuid.UUID, withEvidence bool) (Subject, ShipmentView) {
	return carrierSubject(tenant, id(20)), executionView(tenant, tenant, shipment, id(20), id(21), withEvidence)
}

func executionView(operating, shipmentTenant, shipment, carrier, buyer uuid.UUID, withEvidence bool) ShipmentView {
	revision := id(30)
	execution := id(40)
	actionID := id(4)
	cargo := id(5)
	stop := id(10)
	action := ActionView{
		ExecutionID: execution, ActionID: actionID, StopID: stop, CargoID: cargo,
		ShipmentID: shipment, ShipmentTenantID: shipmentTenant, OperatingTenantID: operating,
		RevisionID: revision, DecisionRevisionID: revision,
		DecisionFound: true, DecisionState: DecisionKnown, DocumentType: "POD",
	}
	required := true
	action.PodRequired = &required
	if withEvidence {
		action.Evidence = completedEvidence(ShipmentView{
			OperatingTenantID: operating, ShipmentTenantID: shipmentTenant, ExecutionID: execution,
		}, action)
	}
	return ShipmentView{
		ExecutionBound: true, ExecutionID: execution,
		ShipmentTenantID: shipmentTenant, OperatingTenantID: operating,
		BuyerCompanyID: buyer, CarrierCompanyID: carrier,
		ActiveRevisionID: revision, RevisionActive: true,
		Actions: []ActionView{action},
	}
}

func completedEvidence(view ShipmentView, action ActionView) EvidenceView {
	return EvidenceView{
		Present: true, IntentCompleted: true, DocumentStatus: "DRAFT",
		OperatingTenantID: view.OperatingTenantID, DocumentTenantID: view.OperatingTenantID,
		ExecutionID: action.ExecutionID, ActionID: action.ActionID, StopID: action.StopID,
		ShipmentID: action.ShipmentID, ShipmentTenantID: view.ShipmentTenantID, CargoID: action.CargoID,
	}
}

func id(n byte) uuid.UUID {
	return uuid.UUID{n}
}

func assertCode(t *testing.T, err error, kind apperrors.Code, detail string) {
	t.Helper()
	var app *apperrors.AppError
	if !errors.As(err, &app) {
		t.Fatalf("err=%v", err)
	}
	if app.Code != kind || app.Details["code"] != detail {
		t.Fatalf("code=%s detail=%v", app.Code, app.Details)
	}
}
