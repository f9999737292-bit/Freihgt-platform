package podauthority

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/freight-platform/shared-go/writeauthority"
	"github.com/freight-platform/shipment-service/internal/domain"
	"github.com/google/uuid"
)

func TestC1EvaluateEligibleProof(t *testing.T) {
	proof, err := evaluate(eligibleFacts())
	if err != nil {
		t.Fatal(err)
	}
	if proof.DocumentTenantID != proof.OperatingTenantID || proof.ShipmentTenantID == proof.OperatingTenantID {
		t.Fatal("document tenant must be the operating tenant and may differ from the shipment tenant")
	}
	if proof.SourceCarrierCompanyID == proof.OperatingCarrierCompanyID {
		t.Fatal("source and operating carriers were collapsed")
	}
}

func TestC1EvaluateDenies(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*ActionFacts)
		reason string
	}{
		{name: "C1-005 missing carrier", mutate: func(f *ActionFacts) { f.SourceCarrierCompanyID = nil }, reason: ReasonCarrierMissing},
		{name: "C1-006 missing driver", mutate: func(f *ActionFacts) { f.ExecutionDriverID = nil }, reason: ReasonDriverMissing},
		{name: "C1-007 missing vehicle", mutate: func(f *ActionFacts) { f.ExecutionVehicleID = nil }, reason: ReasonVehicleMissing},
		{name: "C1-008 revoked relationship", mutate: func(f *ActionFacts) { f.RelationshipStatus = "REVOKED" }, reason: ReasonRelationshipRevoked},
		{name: "C1-009 stale relationship version", mutate: func(f *ActionFacts) { other := uuid.New(); f.HeadVersionID = &other }, reason: ReasonRelationshipVersionStale},
		{name: "C1-010 inactive revision", mutate: func(f *ActionFacts) { f.RevisionStatus = "SUPERSEDED" }, reason: ReasonRevisionInactive},
		{name: "C1-011 cancelled shipment", mutate: func(f *ActionFacts) { f.ShipmentStatus = "CANCELLED" }, reason: ReasonShipmentCancelled},
		{name: "C1-012 completed action", mutate: func(f *ActionFacts) { f.ActionStatus = "COMPLETED" }, reason: ReasonActionIneligible},
		{name: "C1-012 pickup action", mutate: func(f *ActionFacts) { f.ActionType = "PICKUP" }, reason: ReasonActionIneligible},
		{name: "inactive driver", mutate: func(f *ActionFacts) { f.DriverStatus = "SUSPENDED" }, reason: ReasonDriverMissing},
		{name: "foreign driver tenant", mutate: func(f *ActionFacts) { other := uuid.New(); f.DriverTenantID = &other }, reason: ReasonDriverMissing},
		{name: "slot mismatch", mutate: func(f *ActionFacts) { f.ActiveSlotMatches = false }, reason: ReasonAuthorityDenied},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			facts := eligibleFacts()
			tc.mutate(&facts)
			_, err := evaluate(facts)
			if Reason(err) != tc.reason {
				t.Fatalf("reason = %s, err = %v", Reason(err), err)
			}
		})
	}
}

func TestC1IssuerGrantLifecycle(t *testing.T) {
	store := &memStore{action: eligibleFacts()}
	svc := NewService(store, testIssuer(t))
	facts := store.action
	intent, err := svc.IssuePOD(context.Background(), MintRequest{
		Operation:         writeauthority.OpPODActionIntent,
		OperatingTenantID: facts.OperatingTenantID,
		ExecutionID:       facts.ExecutionID,
		ExecutionActionID: facts.ActionID,
		Binding:           intentBinding(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if intent.Claims.Operation != writeauthority.OpPODActionIntent {
		t.Fatal("intent grant was not a new intent operation")
	}
	if intent.Claims.Issuer != writeauthority.IssuerShipment || intent.Claims.Audience != writeauthority.Audience {
		t.Fatal("issuer or audience mismatch")
	}
	if intent.Claims.ExpiresAt-intent.Claims.IssuedAt != int64(writeauthority.MaxTTLSeconds) {
		t.Fatal("ttl was not capped at 60 seconds")
	}
	for _, key := range []string{
		writeauthority.PinShipmentTenantID,
		writeauthority.PinOperatingTenantID,
		writeauthority.PinDocumentTenantID,
		writeauthority.PinSourceCarrierCompanyID,
		writeauthority.PinOperatingCarrierCompanyID,
		writeauthority.PinDriverID,
		writeauthority.PinVehicleID,
		writeauthority.PinActionVersion,
		writeauthority.PinRevisionID,
	} {
		if _, ok := intent.Claims.ResourceBinding[key]; !ok {
			t.Fatalf("missing pin %s", key)
		}
	}
	if intent.Claims.ResourceBinding[writeauthority.PinDocumentTenantID] != facts.OperatingTenantID.String() {
		t.Fatal("document tenant pin was not the operating tenant")
	}
	if intent.Claims.Operation == writeauthority.OpPODActionComplete {
		t.Fatal("C1-016 intent grant authorized complete")
	}

	size := int64(12)
	completeBinding := intentBinding()
	completeBinding.IdempotencyKey = "pod-complete-1"
	completeBinding.ContentSHA256 = strings.Repeat("ab", 32)
	completeBinding.ByteSize = &size
	completeBinding.UploadIntentID = uuid.NewString()
	completeBinding.MIMEType = "image/jpeg"
	complete, err := svc.IssuePOD(context.Background(), MintRequest{
		Operation:         writeauthority.OpPODActionComplete,
		OperatingTenantID: facts.OperatingTenantID,
		ExecutionID:       facts.ExecutionID,
		ExecutionActionID: facts.ActionID,
		Binding:           completeBinding,
	})
	if err != nil {
		t.Fatal(err)
	}
	if complete.Claims.Operation != writeauthority.OpPODActionComplete || complete.Claims.JWTID == intent.Claims.JWTID {
		t.Fatal("C1-016 complete did not receive a fresh grant")
	}
	if complete.Token == intent.Token {
		t.Fatal("complete reused the intent token")
	}

	store.action.RelationshipStatus = "REVOKED"
	_, err = svc.IssuePOD(context.Background(), MintRequest{
		Operation:         writeauthority.OpPODActionComplete,
		OperatingTenantID: facts.OperatingTenantID,
		ExecutionID:       facts.ExecutionID,
		ExecutionActionID: facts.ActionID,
		Binding:           completeBinding,
	})
	if Reason(err) != ReasonRelationshipRevoked {
		t.Fatalf("C1-017 reason = %s", Reason(err))
	}
}

func TestC1DocumentMintDenied(t *testing.T) {
	svc := NewService(&memStore{action: eligibleFacts()}, testIssuer(t))
	issued, err := svc.IssuePOD(context.Background(), MintRequest{Operation: writeauthority.OpDocumentCreate})
	if Reason(err) != ReasonOperationNotAllowed || issued.Token != "" {
		t.Fatalf("C1-013 token=%q err=%v", issued.Token, err)
	}
}

func TestC1RequestSubstitutionAndIdempotency(t *testing.T) {
	facts := eligibleFacts()
	svc := NewService(&memStore{action: facts}, testIssuer(t))
	other := uuid.New()
	_, err := svc.IssuePOD(context.Background(), MintRequest{
		Operation:          writeauthority.OpPODActionIntent,
		OperatingTenantID:  facts.OperatingTenantID,
		ExecutionID:        facts.ExecutionID,
		ExecutionActionID:  facts.ActionID,
		AssertedShipmentID: &other,
		Binding:            intentBinding(),
	})
	if Reason(err) != ReasonRequestBinding {
		t.Fatalf("C1-014 reason = %s", Reason(err))
	}
	version := facts.ActionVersion + 1
	_, err = svc.IssuePOD(context.Background(), MintRequest{
		Operation:             writeauthority.OpPODActionIntent,
		OperatingTenantID:     facts.OperatingTenantID,
		ExecutionID:           facts.ExecutionID,
		ExecutionActionID:     facts.ActionID,
		AssertedActionVersion: &version,
		Binding:               intentBinding(),
	})
	if Reason(err) != ReasonIdempotencyConflict {
		t.Fatalf("C1-018 reason = %s", Reason(err))
	}
	_, err = svc.IssuePOD(context.Background(), MintRequest{
		Operation:         writeauthority.OpPODActionIntent,
		OperatingTenantID: facts.OperatingTenantID,
		ExecutionID:       facts.ExecutionID,
		ExecutionActionID: facts.ActionID,
		Binding:           intentBinding(),
		SuppliedHash:      strings.Repeat("0", 64),
	})
	if Reason(err) != ReasonRequestBinding {
		t.Fatalf("substituted hash reason = %s", Reason(err))
	}
	_, err = svc.ProveAction(context.Background(), ActionQuery{
		OperatingTenantID: facts.OperatingTenantID,
		ExecutionID:       uuid.New(),
		ExecutionActionID: facts.ActionID,
	})
	if Reason(err) != ReasonAuthorityDenied {
		t.Fatalf("C1-003 reason = %s", Reason(err))
	}
}

func TestC1UnavailableFailClosed(t *testing.T) {
	facts := eligibleFacts()
	svc := NewService(&memStore{actionErr: ErrUnavailable}, testIssuer(t))
	_, err := svc.IssuePOD(context.Background(), MintRequest{
		Operation:         writeauthority.OpPODActionIntent,
		OperatingTenantID: facts.OperatingTenantID,
		ExecutionID:       facts.ExecutionID,
		ExecutionActionID: facts.ActionID,
		Binding:           intentBinding(),
	})
	if err != ErrUnavailable {
		t.Fatalf("C1-020 err = %v", err)
	}
	bare := NewService(&memStore{action: facts}, nil)
	if _, err := bare.IssuePOD(context.Background(), MintRequest{Operation: writeauthority.OpPODActionIntent}); err != ErrUnavailable {
		t.Fatal("missing signing key was not fail-closed")
	}
}

func TestC1R1IntentBeforeDeliveryConfirm(t *testing.T) {
	facts := eligibleFacts()
	if facts.ActionStatus != "PENDING" {
		t.Fatal("C1R1-017 fixture action must stay PENDING")
	}
	svc := NewService(&memStore{action: facts}, testIssuer(t))
	issued, err := svc.IssuePOD(context.Background(), MintRequest{
		Operation:         writeauthority.OpPODActionIntent,
		OperatingTenantID: facts.OperatingTenantID,
		ExecutionID:       facts.ExecutionID,
		ExecutionActionID: facts.ActionID,
		Binding:           intentBinding(),
	})
	if err != nil || issued.Token == "" || issued.Claims.Operation != writeauthority.OpPODActionIntent {
		t.Fatalf("C1R1-017 token=%q err=%v", issued.Token, err)
	}
	completed := facts
	completed.ActionStatus = "COMPLETED"
	_, err = NewService(&memStore{action: completed}, testIssuer(t)).IssuePOD(context.Background(), MintRequest{
		Operation:         writeauthority.OpPODActionIntent,
		OperatingTenantID: completed.OperatingTenantID,
		ExecutionID:       completed.ExecutionID,
		ExecutionActionID: completed.ActionID,
		Binding:           intentBinding(),
	})
	if Reason(err) != ReasonActionIneligible {
		t.Fatalf("completed action grant reason = %s", Reason(err))
	}
}

func TestC1GrantAndKeyNotExposed(t *testing.T) {
	secret := "SUPER-SECRET-KEY-MATERIAL"
	_, err := NewIssuerFromPEM("", secret)
	if err == nil || strings.Contains(err.Error(), secret) {
		t.Fatal("C1-021 key material leaked in the error")
	}
	facts := eligibleFacts()
	svc := NewService(&memStore{action: facts}, testIssuer(t))
	issued, err := svc.IssuePOD(context.Background(), MintRequest{
		Operation:         writeauthority.OpPODActionIntent,
		OperatingTenantID: facts.OperatingTenantID,
		ExecutionID:       facts.ExecutionID,
		ExecutionActionID: facts.ActionID,
		Binding:           intentBinding(),
	})
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, "http://document-service.internal/internal/v1/pod-action-evidence", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Internal-Service-Name", "shipment-service")
	PrepareDownstream(req, "internal-token-value", issued.Token)
	logged := HeaderForLog(req.Header)
	blob := strings.Join([]string{logged["X-Bintrans-Write-Grant"], logged["X-Internal-Service-Token"], logged["X-Internal-Service-Name"]}, " ")
	if strings.Contains(blob, issued.Token) || strings.Contains(blob, "internal-token-value") || logged["X-Internal-Service-Name"] != "" {
		t.Fatal("C1-021 grant, token, or unsigned caller name was exposed")
	}
	if req.Header.Get("X-Bintrans-Write-Grant") != issued.Token {
		t.Fatal("trusted hop did not receive the grant header")
	}
}

func TestC1LifecycleWithoutDeadlock(t *testing.T) {
	facts := eligibleFacts()
	facts.ShipmentStatus = domain.ShipmentStatusInTransit
	if _, err := evaluate(facts); err != nil {
		t.Fatal("POD proof required a completed delivery")
	}
	if err := domain.ValidateStatusTransition(domain.ShipmentStatusUnloading, domain.ShipmentStatusDelivered); err != nil {
		t.Fatal(err)
	}
	if FinancialCloseoutAllowed(true, false) {
		t.Fatal("financial closeout proceeded without execution-bound evidence")
	}
	if !FinancialCloseoutAllowed(true, true) || !FinancialCloseoutAllowed(false, false) {
		t.Fatal("closeout predicate rejected a satisfied POD or a shipment that does not require one")
	}
	facts.ActionStatus = "COMPLETED"
	_, err := evaluate(facts)
	if Reason(err) != ReasonActionIneligible {
		t.Fatal("completed action remained eligible")
	}
	if DeliveryConfirmConflictClock(time.Unix(0, 0)) == "" {
		t.Fatal("conflict marker missing")
	}
}

func TestC1IssuerRace(t *testing.T) {
	facts := eligibleFacts()
	svc := NewService(&memStore{action: facts}, testIssuer(t))
	var wg sync.WaitGroup
	errCh := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			binding := intentBinding()
			binding.IdempotencyKey = binding.IdempotencyKey + string(rune('a'+i))
			_, err := svc.IssuePOD(context.Background(), MintRequest{
				Operation:         writeauthority.OpPODActionIntent,
				OperatingTenantID: facts.OperatingTenantID,
				ExecutionID:       facts.ExecutionID,
				ExecutionActionID: facts.ActionID,
				Binding:           binding,
			})
			errCh <- err
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestC1ParentIsNotPODProof(t *testing.T) {
	facts := eligibleFacts()
	parent, err := evaluateParent(ParentFacts{
		ShipmentID:         facts.ShipmentID,
		TenantID:           facts.ShipmentTenantID,
		Status:             facts.ShipmentStatus,
		ShipperCompanyID:   facts.ShipperCompanyID,
		ConsigneeCompanyID: facts.ConsigneeCompanyID,
		CarrierCompanyID:   facts.SourceCarrierCompanyID,
	}, facts.ShipperCompanyID)
	if err != nil || parent.Authority != "parent_shipment" {
		t.Fatal(err)
	}
	if _, err := evaluateParent(ParentFacts{ShipmentID: facts.ShipmentID, TenantID: facts.ShipmentTenantID, Status: "IN_TRANSIT", ShipperCompanyID: facts.ShipperCompanyID}, uuid.New()); Reason(err) != ReasonAuthorityDenied {
		t.Fatal("company existence was treated as shipment authority")
	}
}

type memStore struct {
	action      ActionFacts
	actionErr   error
	parent      ParentFacts
	parentErr   error
	evidence    bool
	evidenceErr error
}

func (m *memStore) LoadAction(_ context.Context, operatingTenantID, executionID, actionID uuid.UUID) (ActionFacts, error) {
	if m.actionErr != nil {
		return ActionFacts{}, m.actionErr
	}
	if operatingTenantID != m.action.OperatingTenantID || executionID != m.action.ExecutionID || actionID != m.action.ActionID {
		return ActionFacts{}, deny(ReasonAuthorityDenied)
	}
	return m.action, nil
}

func (m *memStore) LoadParent(context.Context, uuid.UUID, uuid.UUID) (ParentFacts, error) {
	if m.parentErr != nil {
		return ParentFacts{}, m.parentErr
	}
	return m.parent, nil
}

func (m *memStore) EvidencePresent(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (bool, error) {
	if m.evidenceErr != nil {
		return false, m.evidenceErr
	}
	return m.evidence, nil
}

func eligibleFacts() ActionFacts {
	shipmentID := uuid.New()
	shipmentTenant := uuid.New()
	operatingTenant := uuid.New()
	source := uuid.New()
	operating := uuid.New()
	driver := uuid.New()
	vehicle := uuid.New()
	relationship := uuid.New()
	version := uuid.New()
	return ActionFacts{
		ShipmentID:             shipmentID,
		ShipmentTenantID:       shipmentTenant,
		ShipmentStatus:         "IN_TRANSIT",
		ShipperCompanyID:       uuid.New(),
		ConsigneeCompanyID:     uuid.New(),
		SourceCarrierCompanyID: &source,
		ExecutionID:            uuid.New(),
		OperatingTenantID:      operatingTenant,
		OperatingCarrierID:     operating,
		ExecutionDriverID:      &driver,
		ExecutionVehicleID:     &vehicle,
		RevisionID:             uuid.New(),
		RevisionStatus:         "ACTIVE",
		ActionID:               uuid.New(),
		ExecutionStopID:        uuid.New(),
		ActionShipmentID:       shipmentID,
		ActionShipmentTenantID: shipmentTenant,
		CargoID:                uuid.New(),
		ActionType:             "DELIVERY",
		ActionStatus:           "PENDING",
		ActionVersion:          3,
		ActiveSlotMatches:      true,
		ActionOnActiveRevision: true,
		RelationshipID:         &relationship,
		RelationshipVersionID:  &version,
		PinOperatingCarrierID:  &operating,
		PinSourceCarrierID:     &source,
		RelationshipStatus:     "ACTIVE",
		HeadVersionID:          &version,
		DriverRowID:            &driver,
		DriverTenantID:         &operatingTenant,
		DriverCarrierID:        &operating,
		DriverStatus:           "ACTIVE",
		VehicleRowID:           &vehicle,
		VehicleTenantID:        &operatingTenant,
		VehicleCarrierID:       &operating,
		VehicleStatus:          "ACTIVE",
	}
}

func intentBinding() writeauthority.RequestBinding {
	return writeauthority.RequestBinding{
		Method:            "POST",
		ConcretePath:      "/internal/v1/pod-action-evidence",
		IdempotencyKey:    "pod-intent-1",
		CanonicalBodyJSON: []byte(`{"stage":"intent"}`),
	}
}

func testIssuer(t *testing.T) *writeauthority.Issuer {
	t.Helper()
	public, private, err := writeauthority.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	registry := writeauthority.NewKeyRegistry()
	if err := registry.Register(writeauthority.KeyMaterial{
		KID:        "c1-test",
		Issuer:     writeauthority.IssuerShipment,
		Public:     public,
		Private:    private,
		SigningKey: true,
	}); err != nil {
		t.Fatal(err)
	}
	issuer, err := writeauthority.NewIssuer(writeauthority.IssuerShipment, registry, writeauthority.SystemClock())
	if err != nil {
		t.Fatal(err)
	}
	return issuer
}
