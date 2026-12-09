package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/freight-platform/billing-register-service/internal/domain"
	apperrors "github.com/freight-platform/billing-register-service/internal/platform/errors"
	"github.com/freight-platform/billing-register-service/internal/podguard"
	"github.com/freight-platform/billing-register-service/internal/repository"
)

func TestA2G012PricingAndVATUnchanged(t *testing.T) {
	rate := 20.0
	without, vat, with := domain.CalculateSettlementTotalsDecimal(decimal.RequireFromString("1234.56"), decimal.Zero, &rate)
	if without.String() != "1234.56" || vat.String() != "246.91" || with.String() != "1481.47" {
		t.Fatalf("settlement totals %s %s %s", without, vat, with)
	}
	without, vat, with = domain.CalculateSettlementTotalsDecimal(decimal.RequireFromString("1234.56"), decimal.Zero, nil)
	if without.String() != "1234.56" || !vat.IsZero() || with.String() != "1234.56" {
		t.Fatalf("null vat totals %s %s %s", without, vat, with)
	}
	amounts := domain.CalculateItemAmounts(1.255, 0, 0, nil)
	if amounts.AmountWithoutVAT != 1.25 || amounts.VATAmount != 0 || amounts.AmountWithVAT != 1.25 {
		t.Fatalf("item amounts %+v", amounts)
	}
	if !domain.SettlementDocumentaryProof(false, true) || domain.SettlementDocumentaryProof(false, false) || !domain.SettlementDocumentaryProof(true, false) {
		t.Fatal("documentary proof boolean changed")
	}
}

func TestA2GSettlementGuard(t *testing.T) {
	tenant, shipment := uuid.New(), uuid.New()
	actor := settlementActor(tenant)

	t.Run("A2G-001", func(t *testing.T) {
		store := &settlementStub{ctx: deliveredContext(shipment, false)}
		svc := NewFreightSettlementService(store).WithPODGate(podguard.NewGate(&fixtureAuth{view: requiredView(actor, shipment, false)}))
		_, err := svc.Create(context.Background(), settlementInput(actor, shipment, "k1"))
		if err == nil || store.inserts != 0 {
			t.Fatalf("err=%v inserts=%d", err, store.inserts)
		}
	})

	t.Run("A2G-002", func(t *testing.T) {
		store := &settlementStub{ctx: deliveredContext(shipment, false)}
		svc := NewFreightSettlementService(store).WithPODGate(podguard.NewGate(&fixtureAuth{view: requiredView(actor, shipment, true)}))
		got, err := svc.Create(context.Background(), settlementInput(actor, shipment, "k2"))
		if err != nil || store.inserts != 1 || got == nil || !store.last.ProtectedEvidenceAccepted {
			t.Fatalf("err=%v inserts=%d accepted=%v", err, store.inserts, store.last)
		}
	})

	t.Run("A2G-006", func(t *testing.T) {
		store := &settlementStub{ctx: deliveredContext(shipment, false)}
		svc := NewFreightSettlementService(store).WithPODGate(podguard.NewGate(&fixtureAuth{view: optionalView(actor, shipment)}))
		_, err := svc.Create(context.Background(), settlementInput(actor, shipment, "k6"))
		if err == nil || store.inserts != 0 || store.last.ProtectedEvidenceAccepted {
			t.Fatalf("err=%v inserts=%d accepted=%v", err, store.inserts, store.last.ProtectedEvidenceAccepted)
		}
		store.ctx.HasPOD = true
		_, err = svc.Create(context.Background(), settlementInput(actor, shipment, "k6b"))
		if err != nil || store.inserts != 1 || store.last.ProtectedEvidenceAccepted {
			t.Fatalf("err=%v inserts=%d accepted=%v", err, store.inserts, store.last.ProtectedEvidenceAccepted)
		}
	})

	t.Run("A2G-010", func(t *testing.T) {
		store := &settlementStub{ctx: deliveredContext(shipment, true)}
		svc := NewFreightSettlementService(store).WithPODGate(podguard.NewGate(&fixtureAuth{view: requiredView(actor, shipment, true)}))
		first, err := svc.Create(context.Background(), settlementInput(actor, shipment, "same"))
		if err != nil {
			t.Fatal(err)
		}
		second, err := svc.Create(context.Background(), settlementInput(actor, shipment, "same"))
		if err != nil || first.ID != second.ID || store.inserts != 1 {
			t.Fatalf("err=%v inserts=%d", err, store.inserts)
		}
	})

	t.Run("A2G-011", func(t *testing.T) {
		store := &settlementStub{ctx: deliveredContext(shipment, true)}
		svc := NewFreightSettlementService(store).WithPODGate(podguard.NewGate(&fixtureAuth{view: requiredView(actor, shipment, true)}))
		_, err := svc.Create(context.Background(), domain.CreateFreightSettlementInput{ShipmentID: shipment})
		if err == nil || store.loads != 0 || store.inserts != 0 {
			t.Fatalf("err=%v loads=%d inserts=%d", err, store.loads, store.inserts)
		}
	})

	t.Run("A2G-013", func(t *testing.T) {
		store := &settlementStub{ctx: deliveredContext(shipment, true)}
		svc := NewFreightSettlementService(store).WithPODGate(podguard.NewGate(&fixtureAuth{err: podguard.ErrUnavailable}))
		_, err := svc.Create(context.Background(), settlementInput(actor, shipment, "k13"))
		var app *apperrors.AppError
		if err == nil || !errorAs(err, &app) || app.Code != apperrors.CodeUnavailable || store.inserts != 0 {
			t.Fatalf("err=%v inserts=%d", err, store.inserts)
		}
	})

	t.Run("A2G-014", func(t *testing.T) {
		auth := &fixtureAuth{err: podguard.ErrUnavailable}
		store := &settlementStub{ctx: deliveredContext(shipment, true)}
		svc := NewFreightSettlementService(store).WithPODGate(podguard.ProductionGate(false))
		_, err := svc.Create(context.Background(), settlementInput(actor, shipment, "legacy"))
		if err != nil || auth.calls != 0 || store.inserts != 1 || store.last.ProtectedEvidenceAccepted {
			t.Fatalf("err=%v calls=%d inserts=%d", err, auth.calls, store.inserts)
		}
	})
}

func TestA2GRegisterAndInclusionGuards(t *testing.T) {
	tenant, shipment, other := uuid.New(), uuid.New(), uuid.New()
	buyer := registerActor(tenant)
	actor := buyer
	regID, settlementID := uuid.New(), uuid.New()

	t.Run("item missing evidence", func(t *testing.T) {
		store := newRegisterStub(tenant, buyer.ActorCompanyID, shipment)
		svc := NewBillingRegisterService(store).WithPODGate(podguard.NewGate(&fixtureAuth{view: requiredView(actor, shipment, false)}))
		_, err := svc.AddItem(context.Background(), regID, itemInput(shipment), buyer)
		if err == nil || store.itemInserts != 0 {
			t.Fatalf("err=%v inserts=%d", err, store.itemInserts)
		}
	})

	t.Run("item evidence still requires billing status", func(t *testing.T) {
		store := newRegisterStub(tenant, buyer.ActorCompanyID, shipment)
		store.status = "IN_TRANSIT"
		svc := NewBillingRegisterService(store).WithPODGate(podguard.NewGate(&fixtureAuth{view: requiredView(actor, shipment, true)}))
		_, err := svc.AddItem(context.Background(), regID, itemInput(shipment), buyer)
		if err == nil || store.itemInserts != 0 {
			t.Fatalf("err=%v inserts=%d", err, store.itemInserts)
		}
	})

	t.Run("item evidence permits eligible status", func(t *testing.T) {
		store := newRegisterStub(tenant, buyer.ActorCompanyID, shipment)
		svc := NewBillingRegisterService(store).WithPODGate(podguard.NewGate(&fixtureAuth{view: requiredView(actor, shipment, true)}))
		_, err := svc.AddItem(context.Background(), regID, itemInput(shipment), buyer)
		if err != nil || store.itemInserts != 1 {
			t.Fatalf("err=%v inserts=%d", err, store.itemInserts)
		}
	})

	t.Run("inclusion denied", func(t *testing.T) {
		store := newRegisterStub(tenant, buyer.ActorCompanyID, shipment)
		svc := NewBillingRegisterService(store).WithPODGate(podguard.NewGate(&fixtureAuth{view: requiredView(actor, shipment, false)}))
		_, err := svc.IncludeSettlement(context.Background(), regID, settlementID, buyer)
		if err == nil || store.includeInserts != 0 {
			t.Fatalf("err=%v inserts=%d", err, store.includeInserts)
		}
	})

	t.Run("inclusion idempotent", func(t *testing.T) {
		store := newRegisterStub(tenant, buyer.ActorCompanyID, shipment)
		svc := NewBillingRegisterService(store).WithPODGate(podguard.NewGate(&fixtureAuth{view: requiredView(actor, shipment, true)}))
		first, err := svc.IncludeSettlement(context.Background(), regID, settlementID, buyer)
		if err != nil {
			t.Fatal(err)
		}
		second, err := svc.IncludeSettlement(context.Background(), regID, settlementID, buyer)
		if err != nil || first.Item.ID != second.Item.ID || store.includeInserts != 1 {
			t.Fatalf("err=%v inserts=%d", err, store.includeInserts)
		}
	})

	t.Run("close denied for one missing shipment", func(t *testing.T) {
		store := newRegisterStub(tenant, buyer.ActorCompanyID, shipment)
		store.extraShipment = other
		auth := &multiAuth{views: map[uuid.UUID]podguard.ShipmentView{
			shipment: requiredView(actor, shipment, true),
			other:    requiredView(actor, other, false),
		}}
		svc := NewBillingRegisterService(store).WithPODGate(podguard.NewGate(auth))
		_, err := svc.Close(context.Background(), regID, buyer)
		if err == nil || store.closeWrites != 0 {
			t.Fatalf("err=%v writes=%d", err, store.closeWrites)
		}
	})

	t.Run("close admitted", func(t *testing.T) {
		store := newRegisterStub(tenant, buyer.ActorCompanyID, shipment)
		svc := NewBillingRegisterService(store).WithPODGate(podguard.NewGate(&fixtureAuth{view: requiredView(actor, shipment, true)}))
		_, err := svc.Close(context.Background(), regID, buyer)
		if err != nil || store.closeWrites != 1 {
			t.Fatalf("err=%v writes=%d", err, store.closeWrites)
		}
	})

	t.Run("unauthorized register write", func(t *testing.T) {
		store := newRegisterStub(tenant, buyer.ActorCompanyID, shipment)
		svc := NewBillingRegisterService(store).WithPODGate(podguard.NewGate(&fixtureAuth{view: requiredView(actor, shipment, true)}))
		_, err := svc.AddItem(context.Background(), regID, itemInput(shipment), domain.SettlementActorInput{})
		if err == nil || store.itemInserts != 0 || store.includeInserts != 0 || store.closeWrites != 0 {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("legacy register flow", func(t *testing.T) {
		store := newRegisterStub(tenant, buyer.ActorCompanyID, shipment)
		auth := &fixtureAuth{err: podguard.ErrUnavailable}
		svc := NewBillingRegisterService(store).WithPODGate(podguard.ProductionGate(false))
		if _, err := svc.AddItem(context.Background(), regID, itemInput(shipment), buyer); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.IncludeSettlement(context.Background(), regID, settlementID, buyer); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Close(context.Background(), regID, buyer); err != nil {
			t.Fatal(err)
		}
		if auth.calls != 0 || store.itemInserts != 1 || store.includeInserts != 1 || store.closeWrites != 1 {
			t.Fatalf("calls=%d item=%d include=%d close=%d", auth.calls, store.itemInserts, store.includeInserts, store.closeWrites)
		}
	})
}

func TestR1CrossTenantAndTransactionBinding(t *testing.T) {
	shipment := uuid.New()
	billing := uuid.New()
	carrier := settlementActor(billing)

	t.Run("R1-001", func(t *testing.T) {
		view := partyView(carrier, shipment, true, true)
		shipmentTenant := uuid.New()
		view.ShipmentTenantID = shipmentTenant
		view.Actions[0].ShipmentTenantID = shipmentTenant
		view.Actions[0].Evidence.ShipmentTenantID = shipmentTenant
		store := &settlementStub{ctx: deliveredContext(shipment, false)}
		svc := NewFreightSettlementService(store).WithPODGate(podguard.NewGate(&fixtureAuth{view: view}))
		_, err := svc.Create(context.Background(), settlementInput(carrier, shipment, "r1-001"))
		if err != nil || store.inserts != 1 || view.ShipmentTenantID == view.OperatingTenantID {
			t.Fatalf("err=%v inserts=%d", err, store.inserts)
		}
	})

	t.Run("R1-002", func(t *testing.T) {
		view := partyView(carrier, shipment, true, true)
		outsider := settlementActor(uuid.New())
		store := &settlementStub{ctx: deliveredContext(shipment, false)}
		svc := NewFreightSettlementService(store).WithPODGate(podguard.NewGate(&fixtureAuth{view: view}))
		_, err := svc.Create(context.Background(), settlementInput(outsider, shipment, "r1-002"))
		if err == nil || store.inserts != 0 {
			t.Fatalf("err=%v inserts=%d", err, store.inserts)
		}
	})

	t.Run("R1-003", func(t *testing.T) {
		view := partyView(carrier, shipment, true, true)
		view.Actions[0].Evidence.DocumentTenantID = uuid.New()
		store := &settlementStub{ctx: deliveredContext(shipment, false)}
		svc := NewFreightSettlementService(store).WithPODGate(podguard.NewGate(&fixtureAuth{view: view}))
		_, err := svc.Create(context.Background(), settlementInput(carrier, shipment, "r1-003"))
		if err == nil || store.inserts != 0 {
			t.Fatalf("err=%v inserts=%d", err, store.inserts)
		}
	})

	t.Run("R1-007", func(t *testing.T) {
		buyer := registerActor(billing)
		store := newRegisterStub(billing, buyer.ActorCompanyID, shipment)
		store.growOnClose = true
		svc := NewBillingRegisterService(store).WithPODGate(podguard.NewGate(&fixtureAuth{view: requiredView(buyer, shipment, true)}))
		_, err := svc.Close(context.Background(), uuid.New(), buyer)
		var app *apperrors.AppError
		if err == nil || !errorAs(err, &app) || app.Details["code"] != podguard.CodeMembershipChanged || store.closeWrites != 0 {
			t.Fatalf("err=%v writes=%d", err, store.closeWrites)
		}
	})

	t.Run("R1-010", func(t *testing.T) {
		store := &settlementStub{ctx: deliveredContext(shipment, false)}
		svc := NewFreightSettlementService(store).WithPODGate(podguard.NewGate(&fixtureAuth{
			view: partyView(carrier, shipment, true, true), failAfter: 1,
		}))
		_, err := svc.Create(context.Background(), settlementInput(carrier, shipment, "r1-010"))
		var app *apperrors.AppError
		if err == nil || !errorAs(err, &app) || app.Code != apperrors.CodeUnavailable || store.inserts != 0 {
			t.Fatalf("err=%v inserts=%d", err, store.inserts)
		}
	})

	t.Run("R1-011", func(t *testing.T) {
		buyer := registerActor(billing)
		view := requiredView(buyer, shipment, true)
		view.BuyerCompanyID = uuid.New()
		store := newRegisterStub(billing, buyer.ActorCompanyID, shipment)
		svc := NewBillingRegisterService(store).WithPODGate(podguard.NewGate(&fixtureAuth{view: view}))
		_, err := svc.AddItem(context.Background(), uuid.New(), itemInput(shipment), buyer)
		if err == nil || store.itemInserts != 0 || store.includeInserts != 0 || store.closeWrites != 0 {
			t.Fatalf("err=%v item=%d", err, store.itemInserts)
		}
	})
}

func TestA2GIncludeInRegisterGuard(t *testing.T) {
	tenant, shipment := uuid.New(), uuid.New()
	buyer := registerActor(tenant)
	actor := buyer
	settlementID := uuid.New()

	t.Run("denied", func(t *testing.T) {
		store := &settlementStub{detailShipment: shipment}
		svc := NewFreightSettlementService(store).WithPODGate(podguard.NewGate(&fixtureAuth{view: requiredView(actor, shipment, false)}))
		_, err := svc.IncludeInRegister(context.Background(), settlementID, buyer, "BR-1")
		if err == nil || store.includeWrites != 0 {
			t.Fatalf("err=%v writes=%d", err, store.includeWrites)
		}
	})

	t.Run("idempotent", func(t *testing.T) {
		store := &settlementStub{detailShipment: shipment}
		svc := NewFreightSettlementService(store).WithPODGate(podguard.NewGate(&fixtureAuth{view: requiredView(actor, shipment, true)}))
		first, err := svc.IncludeInRegister(context.Background(), settlementID, buyer, "BR-1")
		if err != nil {
			t.Fatal(err)
		}
		second, err := svc.IncludeInRegister(context.Background(), settlementID, buyer, "BR-1")
		if err != nil || first.ID != second.ID || store.includeWrites != 1 {
			t.Fatalf("err=%v writes=%d", err, store.includeWrites)
		}
	})
}

type fixtureAuth struct {
	view      podguard.ShipmentView
	err       error
	calls     int
	failAfter int
}

func (f *fixtureAuth) Load(context.Context, podguard.Subject, uuid.UUID) (podguard.ShipmentView, error) {
	f.calls++
	if f.failAfter > 0 && f.calls > f.failAfter {
		return podguard.ShipmentView{}, podguard.ErrUnavailable
	}
	if f.err != nil {
		return podguard.ShipmentView{}, f.err
	}
	return f.view, nil
}

type multiAuth struct {
	views map[uuid.UUID]podguard.ShipmentView
}

func (m *multiAuth) Load(_ context.Context, _ podguard.Subject, shipmentID uuid.UUID) (podguard.ShipmentView, error) {
	view, ok := m.views[shipmentID]
	if !ok {
		return podguard.ShipmentView{}, podguard.ErrUnavailable
	}
	return view, nil
}

func requiredView(actor domain.SettlementActorInput, shipment uuid.UUID, withEvidence bool) podguard.ShipmentView {
	return partyView(actor, shipment, true, withEvidence)
}

func optionalView(actor domain.SettlementActorInput, shipment uuid.UUID) podguard.ShipmentView {
	return partyView(actor, shipment, false, false)
}

func partyView(actor domain.SettlementActorInput, shipment uuid.UUID, podRequired, withEvidence bool) podguard.ShipmentView {
	revision, execution, actionID, cargoID, stopID := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	buyer, carrier := uuid.New(), uuid.New()
	shipmentTenant, operating := actor.TenantID, actor.TenantID
	if actor.ActorKind == domain.SettlementActorBuyer {
		buyer = actor.ActorCompanyID
	} else {
		carrier = actor.ActorCompanyID
	}
	action := podguard.ActionView{
		ExecutionID: execution, ActionID: actionID, StopID: stopID, CargoID: cargoID,
		ShipmentID: shipment, ShipmentTenantID: shipmentTenant, OperatingTenantID: operating,
		RevisionID: revision, DecisionRevisionID: revision,
		DecisionFound: true, DecisionState: podguard.DecisionKnown, PodRequired: &podRequired,
	}
	if podRequired {
		action.DocumentType = "POD"
	}
	if withEvidence {
		action.Evidence = podguard.EvidenceView{
			Present: true, IntentCompleted: true, DocumentStatus: "DRAFT",
			OperatingTenantID: operating, DocumentTenantID: operating,
			ExecutionID: execution, ActionID: actionID, StopID: stopID,
			ShipmentID: shipment, ShipmentTenantID: shipmentTenant, CargoID: cargoID,
		}
	}
	return podguard.ShipmentView{
		ExecutionBound: true, ExecutionID: execution,
		ShipmentTenantID: shipmentTenant, OperatingTenantID: operating,
		BuyerCompanyID: buyer, CarrierCompanyID: carrier,
		ActiveRevisionID: revision, RevisionActive: true,
		Actions: []podguard.ActionView{action},
	}
}

type settlementStub struct {
	ctx            *repository.ShipmentSettlementContext
	last           *repository.ShipmentSettlementContext
	detailShipment uuid.UUID
	loads          int
	inserts        int
	includeWrites  int
	existing       *domain.FreightSettlement
	included       *domain.FreightSettlement
	key            string
}

func (s *settlementStub) LoadShipmentContext(context.Context, uuid.UUID, uuid.UUID) (*repository.ShipmentSettlementContext, error) {
	s.loads++
	copy := *s.ctx
	return &copy, nil
}

func (s *settlementStub) CreateSettlement(ctx context.Context, in domain.CreateFreightSettlementInput, ctxData *repository.ShipmentSettlementContext) (*domain.FreightSettlement, error) {
	s.last = ctxData
	proof := domain.SettlementDocumentaryProof(ctxData.HasPOD, ctxData.ProtectedEvidenceAccepted)
	if err := domain.ValidateShipmentEligibleForSettlement(ctxData.ShipmentStatus, proof); err != nil {
		return nil, err
	}
	if s.existing != nil && in.IdempotencyKey == s.key {
		return s.existing, nil
	}
	if err := podguard.Recheck(ctx, nil); err != nil {
		return nil, err
	}
	if bound, ok := podguard.BoundShipment(ctx); ok && bound != in.ShipmentID {
		return nil, apperrors.Conflict("admitted shipment does not match this financial write", nil)
	}
	s.inserts++
	s.key = in.IdempotencyKey
	s.existing = &domain.FreightSettlement{ID: uuid.New(), ShipmentID: in.ShipmentID, TenantID: in.TenantID}
	return s.existing, nil
}

func (s *settlementStub) GetDetail(context.Context, uuid.UUID, uuid.UUID) (*repository.SettlementDetail, error) {
	return &repository.SettlementDetail{Settlement: domain.FreightSettlement{ID: uuid.New(), ShipmentID: s.detailShipment}}, nil
}

func (s *settlementStub) IncludeInRegister(ctx context.Context, _ uuid.UUID, _ domain.SettlementActorInput, _ string) (*domain.FreightSettlement, error) {
	if s.included != nil {
		return s.included, nil
	}
	if err := podguard.Recheck(ctx, nil); err != nil {
		return nil, err
	}
	if bound, ok := podguard.BoundShipment(ctx); ok && bound != s.detailShipment {
		return nil, apperrors.Conflict("admitted shipment does not match this financial write", nil)
	}
	s.includeWrites++
	s.included = &domain.FreightSettlement{ID: uuid.New(), ShipmentID: s.detailShipment}
	return s.included, nil
}

func (s *settlementStub) List(context.Context, domain.ListFreightSettlementsFilter) ([]domain.FreightSettlement, int, error) {
	return nil, 0, nil
}
func (s *settlementStub) ProposeAccessorial(context.Context, uuid.UUID, domain.ProposeAccessorialInput) (*domain.SettlementAccessorial, error) {
	return nil, nil
}
func (s *settlementStub) ReviewAccessorial(context.Context, uuid.UUID, uuid.UUID, domain.SettlementActorInput, bool) (*repository.SettlementDetail, error) {
	return nil, nil
}
func (s *settlementStub) RaiseDispute(context.Context, uuid.UUID, domain.RaiseDisputeInput) (*domain.SettlementDispute, error) {
	return nil, nil
}
func (s *settlementStub) ResolveDispute(context.Context, uuid.UUID, uuid.UUID, domain.ResolveDisputeInput) (*repository.SettlementDetail, error) {
	return nil, nil
}
func (s *settlementStub) TransitionStatus(context.Context, uuid.UUID, domain.SettlementActorInput, string) (*domain.FreightSettlement, error) {
	return nil, nil
}

type registerStub struct {
	tenant         uuid.UUID
	buyer          uuid.UUID
	shipment       uuid.UUID
	status         string
	extraShipment  uuid.UUID
	itemInserts    int
	includeInserts int
	closeWrites    int
	growOnClose    bool
	included       *repository.IncludeSettlementResult
}

func newRegisterStub(tenant, buyer, shipment uuid.UUID) *registerStub {
	return &registerStub{tenant: tenant, buyer: buyer, shipment: shipment, status: domain.ShipmentStatusReadyForBilling}
}

func (s *registerStub) CompanyExists(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}
func (s *registerStub) GetShipmentStatus(context.Context, uuid.UUID, uuid.UUID) (string, error) {
	return s.status, nil
}
func (s *registerStub) SettlementShipmentID(context.Context, uuid.UUID, uuid.UUID) (uuid.UUID, error) {
	return s.shipment, nil
}
func (s *registerStub) Create(context.Context, domain.CreateBillingRegisterInput) (*domain.BillingRegister, error) {
	return nil, nil
}
func (s *registerStub) CreateWithAudit(context.Context, domain.CreateBillingRegisterInput, domain.SettlementActorInput) (*domain.BillingRegister, error) {
	return nil, nil
}
func (s *registerStub) GetDetail(context.Context, uuid.UUID, uuid.UUID) (*repository.RegisterDetail, error) {
	return nil, nil
}
func (s *registerStub) List(context.Context, domain.ListBillingRegistersFilter) ([]domain.BillingRegister, int, error) {
	return nil, 0, nil
}
func (s *registerStub) GetByIDAndTenant(_ context.Context, id, tenantID uuid.UUID) (*domain.BillingRegister, error) {
	return &domain.BillingRegister{ID: id, TenantID: tenantID, CustomerCompanyID: s.buyer, Status: domain.RegisterStatusDraft, Version: 1}, nil
}
func (s *registerStub) AddItem(ctx context.Context, _ uuid.UUID, _ domain.ItemAmounts, in domain.CreateBillingRegisterItemInput) (*domain.BillingRegisterItem, error) {
	if err := podguard.Recheck(ctx, nil); err != nil {
		return nil, err
	}
	if bound, ok := podguard.BoundShipment(ctx); ok && bound != in.ShipmentID {
		return nil, apperrors.Conflict("admitted shipment does not match this financial write", nil)
	}
	s.itemInserts++
	return &domain.BillingRegisterItem{ID: uuid.New()}, nil
}
func (s *registerStub) ListItems(context.Context, uuid.UUID, uuid.UUID) ([]domain.BillingRegisterItem, error) {
	return nil, nil
}
func (s *registerStub) DeleteItem(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return nil
}
func (s *registerStub) Calculate(context.Context, uuid.UUID, uuid.UUID, int) (*domain.BillingRegister, error) {
	return nil, nil
}
func (s *registerStub) CalculateForActor(context.Context, uuid.UUID, domain.SettlementActorInput) (*domain.BillingRegister, error) {
	return nil, nil
}
func (s *registerStub) RecalculateAfterItemChange(context.Context, uuid.UUID, uuid.UUID, int) (*domain.BillingRegister, error) {
	return nil, nil
}
func (s *registerStub) Approve(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, int) (*domain.BillingRegister, error) {
	return nil, nil
}
func (s *registerStub) ApproveForActor(context.Context, uuid.UUID, domain.SettlementActorInput) (*domain.BillingRegister, error) {
	return nil, nil
}
func (s *registerStub) UpdateStatus(context.Context, uuid.UUID, uuid.UUID, string, int) (*domain.BillingRegister, error) {
	return nil, nil
}
func (s *registerStub) TransitionStatusForActor(ctx context.Context, _ uuid.UUID, _ domain.SettlementActorInput, _ string, _ string, _ func(string) error) (*domain.BillingRegister, error) {
	if err := podguard.Recheck(ctx, nil); err != nil {
		return nil, err
	}
	actual := []uuid.UUID{}
	if s.shipment != uuid.Nil {
		actual = append(actual, s.shipment)
	}
	if s.extraShipment != uuid.Nil {
		actual = append(actual, s.extraShipment)
	}
	if s.growOnClose {
		actual = append(actual, uuid.New())
	}
	if err := podguard.RequireShipmentSet(ctx, actual); err != nil {
		return nil, err
	}
	s.closeWrites++
	return &domain.BillingRegister{ID: uuid.New(), Status: domain.RegisterStatusClosed}, nil
}
func (s *registerStub) SyncPaidFromPaymentObligation(context.Context, uuid.UUID, uuid.UUID) (*domain.BillingRegister, error) {
	return nil, nil
}
func (s *registerStub) IncludeSettlement(ctx context.Context, _ uuid.UUID, _ uuid.UUID, _ domain.SettlementActorInput) (*repository.IncludeSettlementResult, error) {
	if s.included != nil {
		return s.included, nil
	}
	if err := podguard.Recheck(ctx, nil); err != nil {
		return nil, err
	}
	if bound, ok := podguard.BoundShipment(ctx); ok && bound != s.shipment {
		return nil, apperrors.Conflict("admitted shipment does not match this financial write", nil)
	}
	s.includeInserts++
	s.included = &repository.IncludeSettlementResult{Item: &domain.BillingRegisterItem{ID: uuid.New(), ShipmentID: s.shipment}}
	return s.included, nil
}
func (s *registerStub) RemoveSettlement(context.Context, uuid.UUID, uuid.UUID, domain.SettlementActorInput) (*domain.BillingRegister, error) {
	return nil, nil
}
func (s *registerStub) GetDetailByTenant(_ context.Context, id, tenantID uuid.UUID) (*repository.RegisterDetail, error) {
	items := []domain.BillingRegisterItem{{ID: uuid.New(), ShipmentID: s.shipment}}
	if s.extraShipment != uuid.Nil {
		items = append(items, domain.BillingRegisterItem{ID: uuid.New(), ShipmentID: s.extraShipment})
	}
	return &repository.RegisterDetail{
		Register: &domain.BillingRegister{ID: id, TenantID: tenantID, CustomerCompanyID: s.buyer, Status: domain.RegisterStatusPaid},
		Items:    items,
	}, nil
}
func (s *registerStub) SimulateRegisterAuditFailureForTest(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}
func (s *registerStub) SimulateCalculateAuditFailureForTest(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}

func settlementActor(tenant uuid.UUID) domain.SettlementActorInput {
	return domain.SettlementActorInput{
		TenantID: tenant, ActorCompanyID: uuid.New(), ActorUserID: uuid.New(),
		ActorKind: domain.SettlementActorCarrier,
	}
}

func registerActor(tenant uuid.UUID) domain.SettlementActorInput {
	return domain.SettlementActorInput{
		TenantID: tenant, ActorCompanyID: uuid.New(), ActorUserID: uuid.New(),
		ActorKind: domain.SettlementActorBuyer,
	}
}

func settlementInput(actor domain.SettlementActorInput, shipment uuid.UUID, key string) domain.CreateFreightSettlementInput {
	return domain.CreateFreightSettlementInput{
		TenantID: actor.TenantID, ShipmentID: shipment, ActorCompanyID: actor.ActorCompanyID,
		ActorKind: actor.ActorKind, ActorUserID: actor.ActorUserID, IdempotencyKey: key,
	}
}

func itemInput(shipment uuid.UUID) domain.CreateBillingRegisterItemInput {
	return domain.CreateBillingRegisterItemInput{ShipmentID: shipment, BaseAmount: 100}
}

func deliveredContext(shipment uuid.UUID, hasPOD bool) *repository.ShipmentSettlementContext {
	return &repository.ShipmentSettlementContext{
		ShipmentID: shipment, ShipmentStatus: domain.ShipmentStatusDelivered, HasPOD: hasPOD,
		AgreedFreightAmount: decimal.RequireFromString("1234.56"), CurrencyCode: "RUB",
	}
}

func errorAs(err error, target **apperrors.AppError) bool {
	if err == nil {
		return false
	}
	app, ok := err.(*apperrors.AppError)
	if !ok {
		return false
	}
	*target = app
	return true
}
