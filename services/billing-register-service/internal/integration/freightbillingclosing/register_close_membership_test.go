//go:build integration

package freightbillingclosing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/freight-platform/billing-register-service/internal/domain"
	apperrors "github.com/freight-platform/billing-register-service/internal/platform/errors"
	"github.com/freight-platform/billing-register-service/internal/podguard"
)

func TestR1PostgresRegisterCloseMembership(t *testing.T) {
	env := setupEnv(t)
	ctx := context.Background()
	tenant, buyer, contractor := uuid.New(), uuid.New(), uuid.New()
	shipmentA, shipmentB := uuid.New(), uuid.New()
	regID := uuid.New()
	number := "R1-" + regID.String()[:8]
	if _, err := env.pool.Exec(ctx, `
		INSERT INTO billing.billing_registers (
			id, tenant_id, register_number, customer_company_id, contractor_company_id,
			period_from, period_to, status
		) VALUES ($1,$2,$3,$4,$5, CURRENT_DATE, CURRENT_DATE, 'PAID')`,
		regID, tenant, number, buyer, contractor); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = env.pool.Exec(context.Background(), `DELETE FROM billing.billing_register_audit_events WHERE register_id = $1`, regID)
		_, _ = env.pool.Exec(context.Background(), `DELETE FROM billing.billing_register_items WHERE register_id = $1`, regID)
		_, _ = env.pool.Exec(context.Background(), `DELETE FROM billing.billing_registers WHERE id = $1`, regID)
	})
	if _, err := env.pool.Exec(ctx, `
		INSERT INTO billing.billing_register_items (tenant_id, register_id, shipment_id, base_amount)
		VALUES ($1,$2,$3,1)`, tenant, regID, shipmentA); err != nil {
		t.Fatal(err)
	}

	hold, err := env.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer hold.Rollback(ctx)
	if _, err := hold.Exec(ctx, `SELECT id FROM billing.billing_registers WHERE id = $1 FOR UPDATE`, regID); err != nil {
		t.Fatal(err)
	}

	actor := domain.SettlementActorInput{
		TenantID: tenant, ActorCompanyID: buyer, ActorUserID: uuid.New(), ActorKind: domain.SettlementActorBuyer,
	}
	closeErr := make(chan error, 1)
	go func() {
		cctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cctx = podguard.WithShipmentSet(cctx, []uuid.UUID{shipmentA})
		_, err := env.registerRepo.TransitionStatusForActor(
			cctx, regID, actor, domain.RegisterStatusClosed, domain.RegisterAuditClosed, domain.ValidateCloseRegisterStatus,
		)
		closeErr <- err
	}()

	time.Sleep(300 * time.Millisecond)
	if _, err := hold.Exec(ctx, `
		INSERT INTO billing.billing_register_items (tenant_id, register_id, shipment_id, base_amount)
		VALUES ($1,$2,$3,1)`, tenant, regID, shipmentB); err != nil {
		t.Fatal(err)
	}
	if err := hold.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	err = <-closeErr
	var app *apperrors.AppError
	if !errors.As(err, &app) || app.Details["code"] != podguard.CodeMembershipChanged {
		t.Fatalf("close err=%v", err)
	}
	var status string
	if err := env.pool.QueryRow(ctx, `SELECT status FROM billing.billing_registers WHERE id = $1`, regID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != domain.RegisterStatusPaid {
		t.Fatalf("status=%s", status)
	}
}
