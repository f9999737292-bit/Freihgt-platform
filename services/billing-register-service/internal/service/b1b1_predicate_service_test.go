package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/freight-platform/billing-register-service/internal/domain"
	apperrors "github.com/freight-platform/billing-register-service/internal/platform/errors"
	"github.com/freight-platform/billing-register-service/internal/repository"
)

func TestB1B1GetByIDRejectsCallerTenantThatDiffersFromActor(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	companyID := uuid.New()
	store := &mockRegisterStore{}
	svc := NewBillingRegisterService(store)
	_, err := svc.GetByID(context.Background(), uuid.New(), uuid.New(), testBuyerActor(tenantID, companyID, uuid.New()))
	assertServiceCode(t, err, apperrors.CodeForbidden)
	if store.getDetailByTenantCalls != 0 {
		t.Fatalf("store was called for a tenant that does not match the actor: %d", store.getDetailByTenantCalls)
	}
}

func TestB1B1GetByIDForeignTenantParentIsNotFound(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	companyID := uuid.New()
	store := &mockRegisterStore{
		getDetailByTenantFn: func(context.Context, uuid.UUID, uuid.UUID) (*repository.RegisterDetail, error) {
			return nil, apperrors.NotFound("billing register not found")
		},
	}
	svc := NewBillingRegisterService(store)
	_, err := svc.GetByID(context.Background(), uuid.New(), tenantID, testBuyerActor(tenantID, companyID, uuid.New()))
	assertServiceCode(t, err, apperrors.CodeNotFound)
}

func TestB1B1GetByIDDeniesCrossCompanyAccess(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	buyerID := uuid.New()
	otherBuyerID := uuid.New()
	carrierID := uuid.New()
	store := &mockRegisterStore{
		getDetailByTenantFn: func(_ context.Context, id, gotTenant uuid.UUID) (*repository.RegisterDetail, error) {
			if gotTenant != tenantID {
				t.Fatalf("detail lookup used %s, want actor tenant %s", gotTenant, tenantID)
			}
			return &repository.RegisterDetail{Register: &domain.BillingRegister{
				ID: id, TenantID: tenantID, CustomerCompanyID: buyerID, ContractorCompanyID: carrierID,
			}}, nil
		},
	}
	svc := NewBillingRegisterService(store)
	_, err := svc.GetByID(context.Background(), uuid.New(), tenantID, testBuyerActor(tenantID, otherBuyerID, uuid.New()))
	assertServiceCode(t, err, apperrors.CodeForbidden)
}

func TestB1B1GetByIDPreservesMatchingTenantAndCompany(t *testing.T) {
	t.Parallel()
	tenantID := uuid.New()
	buyerID := uuid.New()
	carrierID := uuid.New()
	registerID := uuid.New()
	store := &mockRegisterStore{
		getDetailByTenantFn: func(_ context.Context, id, gotTenant uuid.UUID) (*repository.RegisterDetail, error) {
			if id != registerID || gotTenant != tenantID {
				t.Fatalf("lookup id=%s tenant=%s", id, gotTenant)
			}
			return &repository.RegisterDetail{Register: &domain.BillingRegister{
				ID: id, TenantID: tenantID, CustomerCompanyID: buyerID, ContractorCompanyID: carrierID,
			}}, nil
		},
	}
	svc := NewBillingRegisterService(store)
	detail, err := svc.GetByID(context.Background(), registerID, tenantID, testBuyerActor(tenantID, buyerID, uuid.New()))
	if err != nil {
		t.Fatalf("matching tenant and company: %v", err)
	}
	if detail.Register.ID != registerID || detail.Register.CustomerCompanyID != buyerID {
		t.Fatalf("detail was not the caller register")
	}
}

func assertServiceCode(t *testing.T, err error, code apperrors.Code) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected %s", code)
	}
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != code {
		t.Fatalf("expected %s, got %v", code, err)
	}
}
