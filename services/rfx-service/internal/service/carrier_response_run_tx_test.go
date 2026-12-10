package service

import (
	"testing"

	"github.com/freight-platform/rfx-service/internal/repository"
	"github.com/jackc/pgx/v5"
)

type stubTx struct{ pgx.Tx }

func TestCarrierResponseAuditTxBindsRepository(t *testing.T) {
	audit := repository.NewAuditRepository(nil)
	svc := &CarrierResponseService{audit: audit}

	bound := svc.auditTx(stubTx{})
	ar, ok := bound.(*repository.AuditRepository)
	if !ok {
		t.Fatalf("expected *AuditRepository, got %T", bound)
	}
	if ar == audit {
		t.Fatal("auditTx must return WithTx-bound recorder, not the pool-backed instance")
	}
	if svc.auditTx(nil) != audit {
		t.Fatal("nil tx must keep pool-backed recorder")
	}
}
