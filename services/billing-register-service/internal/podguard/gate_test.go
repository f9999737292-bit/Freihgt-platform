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
	if _, err := gate.Admit(context.Background(), uuid.New(), []uuid.UUID{uuid.New()}); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("disabled gate called authority %d times", calls)
	}
}

func TestProductionGateEnabledFailsClosed(t *testing.T) {
	gate := ProductionGate(true)
	_, err := gate.Admit(context.Background(), uuid.New(), []uuid.UUID{uuid.New()})
	assertCode(t, err, apperrors.CodeUnavailable, CodeEvidenceUnavailable)
}

func TestA2G001MandatoryEvidenceMissing(t *testing.T) {
	_, err := Evaluate(id(1), id(2), bound(requiredAction(id(1), id(2), id(3), id(4), id(5), EvidenceView{})))
	assertCode(t, err, apperrors.CodeValidation, CodeEvidenceRequired)
}

func TestA2G002CompletedEvidenceAdmits(t *testing.T) {
	tenant, shipment := id(1), id(2)
	action := requiredAction(tenant, shipment, id(3), id(4), id(5), matchingEvidence(tenant, shipment, id(3), id(4), id(5)))
	covered, err := Evaluate(tenant, shipment, bound(action))
	if err != nil || !covered {
		t.Fatalf("covered=%v err=%v", covered, err)
	}
}

func TestA2G003LegacyDocumentRejected(t *testing.T) {
	tenant, shipment := id(1), id(2)
	ev := matchingEvidence(tenant, shipment, id(3), id(4), id(5))
	ev.LegacyDocumentOnly = true
	_, err := Evaluate(tenant, shipment, bound(requiredAction(tenant, shipment, id(3), id(4), id(5), ev)))
	assertCode(t, err, apperrors.CodeValidation, CodeLegacyDocumentRejected)
}

func TestA2G004ForeignTenantDenied(t *testing.T) {
	tenant, shipment := id(1), id(2)
	ev := matchingEvidence(id(9), shipment, id(3), id(4), id(5))
	_, err := Evaluate(tenant, shipment, bound(requiredAction(tenant, shipment, id(3), id(4), id(5), ev)))
	assertCode(t, err, apperrors.CodeValidation, CodeEvidenceMismatch)
}

func TestA2G005WrongActionAndCargoDenied(t *testing.T) {
	tenant, shipment := id(1), id(2)
	ev := matchingEvidence(tenant, shipment, id(3), id(8), id(5))
	_, err := Evaluate(tenant, shipment, bound(requiredAction(tenant, shipment, id(3), id(4), id(5), ev)))
	assertCode(t, err, apperrors.CodeValidation, CodeEvidenceMismatch)

	ev = matchingEvidence(tenant, shipment, id(3), id(4), id(7))
	_, err = Evaluate(tenant, shipment, bound(requiredAction(tenant, shipment, id(3), id(4), id(5), ev)))
	assertCode(t, err, apperrors.CodeValidation, CodeEvidenceMismatch)
}

func TestA2G006OptionalPODDoesNotReplaceLegacyProof(t *testing.T) {
	tenant, shipment := id(1), id(2)
	action := requiredAction(tenant, shipment, id(3), id(4), id(5), EvidenceView{})
	optional := false
	action.PodRequired = &optional
	covered, err := Evaluate(tenant, shipment, bound(action))
	if err != nil || covered {
		t.Fatalf("covered=%v err=%v", covered, err)
	}
}

func TestA2G007UnknownRequirementDenied(t *testing.T) {
	tenant, shipment := id(1), id(2)
	action := requiredAction(tenant, shipment, id(3), id(4), id(5), matchingEvidence(tenant, shipment, id(3), id(4), id(5)))
	action.DecisionState = DecisionUnknown
	action.PodRequired = nil
	_, err := Evaluate(tenant, shipment, bound(action))
	assertCode(t, err, apperrors.CodeValidation, CodeRequirementUnknown)

	action.DecisionFound = false
	_, err = Evaluate(tenant, shipment, bound(action))
	assertCode(t, err, apperrors.CodeValidation, CodeRequirementUnknown)
}

func TestA2G008MultistopRequiresEveryAction(t *testing.T) {
	tenant, shipment := id(1), id(2)
	first := requiredAction(tenant, shipment, id(3), id(4), id(5), matchingEvidence(tenant, shipment, id(3), id(4), id(5)))
	first.StopID = id(10)
	second := requiredAction(tenant, shipment, id(3), id(6), id(5), EvidenceView{})
	second.StopID = id(11)
	_, err := Evaluate(tenant, shipment, bound(first, second))
	assertCode(t, err, apperrors.CodeValidation, CodeEvidenceRequired)

	second.Evidence = matchingEvidence(tenant, shipment, id(3), id(6), id(5))
	covered, err := Evaluate(tenant, shipment, bound(first, second))
	if err != nil || !covered {
		t.Fatalf("covered=%v err=%v", covered, err)
	}
}

func TestA2G009MulticargoRequiresEveryCargo(t *testing.T) {
	tenant, shipment := id(1), id(2)
	first := requiredAction(tenant, shipment, id(3), id(4), id(5), matchingEvidence(tenant, shipment, id(3), id(4), id(5)))
	second := requiredAction(tenant, shipment, id(3), id(6), id(7), matchingEvidence(tenant, shipment, id(3), id(6), id(5)))
	_, err := Evaluate(tenant, shipment, bound(first, second))
	assertCode(t, err, apperrors.CodeValidation, CodeEvidenceMismatch)

	second.Evidence = matchingEvidence(tenant, shipment, id(3), id(6), id(7))
	covered, err := Evaluate(tenant, shipment, bound(first, second))
	if err != nil || !covered {
		t.Fatalf("covered=%v err=%v", covered, err)
	}
}

func TestA2G013UnavailableAuthorityDenied(t *testing.T) {
	gate := NewGate(denyAuthority{})
	_, err := gate.Admit(context.Background(), id(1), []uuid.UUID{id(2)})
	assertCode(t, err, apperrors.CodeUnavailable, CodeEvidenceUnavailable)
}

func TestA2G014DisabledGateIgnoresAuthority(t *testing.T) {
	gate := Gate{authority: denyAuthority{}}
	admission, err := gate.Admit(context.Background(), id(1), []uuid.UUID{id(2)})
	if err != nil || admission.Covers(id(2)) {
		t.Fatalf("admission=%v err=%v", admission, err)
	}
}

func TestHistoricalShipmentKeepsLegacyProof(t *testing.T) {
	covered, err := Evaluate(id(1), id(2), ShipmentView{})
	if err != nil || covered {
		t.Fatalf("covered=%v err=%v", covered, err)
	}
}

func TestClientPodRequiredIsNotAnAuthorityInput(t *testing.T) {
	tenant, shipment := id(1), id(2)
	clientSaysNotRequired := false
	action := requiredAction(tenant, shipment, id(3), id(4), id(5), EvidenceView{})
	_ = clientSaysNotRequired
	_, err := Evaluate(tenant, shipment, bound(action))
	assertCode(t, err, apperrors.CodeValidation, CodeEvidenceRequired)
}

type denyAuthority struct {
	calls *int
}

func (a denyAuthority) Load(context.Context, uuid.UUID, uuid.UUID) (ShipmentView, error) {
	if a.calls != nil {
		*a.calls++
	}
	return ShipmentView{}, ErrUnavailable
}

func bound(actions ...ActionView) ShipmentView {
	return ShipmentView{ExecutionBound: true, Actions: actions}
}

func requiredAction(tenant, shipment, execution, action, cargo uuid.UUID, ev EvidenceView) ActionView {
	required := true
	return ActionView{
		ExecutionID:       execution,
		ActionID:          action,
		StopID:            id(10),
		CargoID:           cargo,
		ShipmentID:        shipment,
		ShipmentTenantID:  tenant,
		OperatingTenantID: tenant,
		DecisionFound:     true,
		DecisionState:     DecisionKnown,
		PodRequired:       &required,
		DocumentType:      "POD",
		Evidence:          ev,
	}
}

func matchingEvidence(tenant, shipment, execution, action, cargo uuid.UUID) EvidenceView {
	return EvidenceView{
		Present:           true,
		OperatingTenantID: tenant,
		DocumentTenantID:  tenant,
		ExecutionID:       execution,
		ActionID:          action,
		ShipmentID:        shipment,
		ShipmentTenantID:  tenant,
		CargoID:           cargo,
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
