package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/freight-platform/billing-register-service/internal/podguard"
)

func billingSubject(tenantID, companyID uuid.UUID, actorKind string) podguard.Subject {
	return podguard.Subject{
		BillingActorTenant: tenantID,
		ActorCompanyID:     companyID,
		ActorKind:          actorKind,
	}
}

// bindPodWrite attaches a second admission to the open billing transaction.
// A disabled gate leaves the context unchanged, so the legacy single-statement
// item insert stays in place. The recheck calls the same authority. It does not
// open HTTP and it does not take another pool connection. Production still fails
// closed in Admit, before a write transaction starts.
func bindPodWrite(ctx context.Context, gate podguard.Gate, subject podguard.Subject, shipmentIDs []uuid.UUID) context.Context {
	if !gate.Enabled() {
		return ctx
	}
	ids := append([]uuid.UUID(nil), shipmentIDs...)
	ctx = podguard.WithRecheck(ctx, func(recheckCtx context.Context, _ podguard.Querier) error {
		_, err := gate.Admit(recheckCtx, subject, ids)
		return err
	})
	if len(ids) == 1 {
		ctx = podguard.WithBoundShipment(ctx, ids[0])
	}
	return ctx
}
