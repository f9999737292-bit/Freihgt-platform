package repository

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/freight-platform/billing-register-service/internal/domain"
)

// B1B-1 removes the unscoped repository signatures. Go allows one method per
// name, so these assignments fail to compile if GetByID or GetDetail drop tenantID.
func TestB1B1RepositorySignaturesRequireTenant(t *testing.T) {
	t.Parallel()
	var scoped interface {
		GetByID(ctx context.Context, id, tenantID uuid.UUID) (*domain.BillingRegister, error)
		GetDetail(ctx context.Context, id, tenantID uuid.UUID) (*RegisterDetail, error)
	} = (*BillingRegisterRepository)(nil)
	if scoped == nil {
		t.Fatal("tenant-scoped repository methods are missing")
	}
}
