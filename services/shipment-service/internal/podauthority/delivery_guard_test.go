package podauthority

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestC1R1CompletionPolicy(t *testing.T) {
	subject := sampleDelivery()
	required := knownDecision(subject, true)
	optional := knownDecision(subject, false)

	if got := CompletionDenial(required, subject, false, nil); got != DenialEvidenceRequired {
		t.Fatalf("C1R1-001/003 missing evidence = %s", got)
	}
	if got := CompletionDenial(required, subject, true, nil); got != "" {
		t.Fatalf("matching evidence = %s", got)
	}
	if got := CompletionDenial(optional, subject, false, nil); got != "" {
		t.Fatalf("C1R1-007 optional = %s", got)
	}
	if got := CompletionDenial(RequirementFact{}, subject, true, nil); got != DenialRequirementUnknown {
		t.Fatalf("C1R1-008 missing decision = %s", got)
	}
	unknown := required
	unknown.State = "UNKNOWN"
	unknown.PodRequired = nil
	if got := CompletionDenial(unknown, subject, true, nil); got != DenialRequirementUnknown {
		t.Fatalf("stored unknown = %s", got)
	}
	if got := CompletionDenial(required, subject, false, ErrUnavailable); got != DenialEvidenceUnavailable {
		t.Fatalf("C1R1-009 unavailable = %s", got)
	}
	wrongDocument := required
	wrongDocument.DocumentType = "INVOICE"
	if got := CompletionDenial(wrongDocument, subject, true, nil); got != DenialRequirementUnknown {
		t.Fatalf("non-POD document = %s", got)
	}
	otherCargo := subject
	otherCargo.CargoID = uuid.New()
	if got := CompletionDenial(required, otherCargo, true, nil); got != DenialRequirementUnknown {
		t.Fatalf("C1R1-006/014 return cargo = %s", got)
	}
	cancelled := subject
	cancelled.ShipmentStatus = "CANCELLED"
	if got := CompletionDenial(required, cancelled, true, nil); got != DenialShipmentCancelled {
		t.Fatalf("cancelled = %s", got)
	}
	stale := required
	otherRevision := uuid.New()
	stale.RevisionID = &otherRevision
	if got := CompletionDenial(stale, subject, true, nil); got != DenialRevisionMismatch {
		t.Fatalf("C1R1-016 revision = %s", got)
	}
	present, err := UnavailableEvidenceAuthority{}.CompletedEvidence(t.Context(), EvidenceSubject{})
	if present || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("unavailable authority present=%v err=%v", present, err)
	}
}

func sampleDelivery() DeliverySubject {
	revision := uuid.New()
	return DeliverySubject{
		OperatingTenantID: uuid.New(),
		ExecutionID:       uuid.New(),
		ActiveRevisionID:  revision,
		ActionID:          uuid.New(),
		StopID:            uuid.New(),
		ShipmentID:        uuid.New(),
		ShipmentTenantID:  uuid.New(),
		CargoID:           uuid.New(),
		ShipmentStatus:    "UNLOADING",
	}
}

func knownDecision(subject DeliverySubject, required bool) RequirementFact {
	revision := subject.ActiveRevisionID
	value := required
	documentType := ""
	if required {
		documentType = "POD"
	}
	return RequirementFact{
		Found:        true,
		State:        "KNOWN",
		PodRequired:  &value,
		DocumentType: documentType,
		RevisionID:   &revision,
		ExecutionID:  subject.ExecutionID,
		StopID:       subject.StopID,
		ShipmentID:   subject.ShipmentID,
		CargoID:      subject.CargoID,
	}
}
