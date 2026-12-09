//go:build integration

package freightbillingclosing

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	apperrors "github.com/freight-platform/billing-register-service/internal/platform/errors"
)

// B1-025 and B1-026. Runs only against TEST_DATABASE_URL. setupEnv skips when
// that variable is unset, so this file does not open a default or live database.
func TestB1B1ForeignTenantRegisterPredicates(t *testing.T) {
	env := setupEnv(t)
	fix := seedFixture(t, env.pool)
	ctx := context.Background()
	reg := createRegister(t, env, fix, "B1B1-"+uuid.NewString()[:8])
	ownShipment := uuid.New()
	foreignShipment := uuid.New()

	if _, err := env.pool.Exec(ctx, `
		INSERT INTO billing.billing_register_items (
			tenant_id, register_id, shipment_id, amount_without_vat, vat_amount, amount_with_vat
		) VALUES ($1,$2,$3,100,20,120), ($4,$2,$5,900,180,1080)
	`, fix.TenantID, reg.ID, ownShipment, fix.OtherTenantID, foreignShipment); err != nil {
		t.Fatalf("items: %v", err)
	}
	if _, err := env.pool.Exec(ctx, `
		INSERT INTO billing.closing_document_packages (tenant_id, register_id, package_number, package_type)
		VALUES ($1,$2,$3,'CUSTOM'), ($4,$2,$5,'CUSTOM')
	`, fix.TenantID, reg.ID, "PKG-OWN-"+reg.ID.String()[:8], fix.OtherTenantID, "PKG-FOREIGN-"+reg.ID.String()[:8]); err != nil {
		t.Fatalf("packages: %v", err)
	}
	if _, err := env.pool.Exec(ctx, `
		INSERT INTO billing.invoices (
			tenant_id, register_id, invoice_number, invoice_date, seller_company_id, buyer_company_id
		) VALUES ($1,$2,$3,CURRENT_DATE,$4,$5), ($6,$2,$7,CURRENT_DATE,$4,$5)
	`, fix.TenantID, reg.ID, "INV-OWN-"+reg.ID.String()[:8], fix.CarrierA, fix.BuyerID, fix.OtherTenantID, "INV-FOREIGN-"+reg.ID.String()[:8]); err != nil {
		t.Fatalf("invoices: %v", err)
	}
	if _, err := env.pool.Exec(ctx, `
		INSERT INTO billing.acts (
			tenant_id, register_id, act_number, act_date, seller_company_id, buyer_company_id
		) VALUES ($1,$2,$3,CURRENT_DATE,$4,$5), ($6,$2,$7,CURRENT_DATE,$4,$5)
	`, fix.TenantID, reg.ID, "ACT-OWN-"+reg.ID.String()[:8], fix.CarrierA, fix.BuyerID, fix.OtherTenantID, "ACT-FOREIGN-"+reg.ID.String()[:8]); err != nil {
		t.Fatalf("acts: %v", err)
	}
	if _, err := env.pool.Exec(ctx, `
		INSERT INTO billing.vat_invoices (
			tenant_id, register_id, vat_invoice_number, vat_invoice_date, seller_company_id, buyer_company_id
		) VALUES ($1,$2,$3,CURRENT_DATE,$4,$5), ($6,$2,$7,CURRENT_DATE,$4,$5)
	`, fix.TenantID, reg.ID, "VAT-OWN-"+reg.ID.String()[:8], fix.CarrierA, fix.BuyerID, fix.OtherTenantID, "VAT-FOREIGN-"+reg.ID.String()[:8]); err != nil {
		t.Fatalf("vat invoices: %v", err)
	}
	if _, err := env.pool.Exec(ctx, `
		INSERT INTO billing.upd_documents (
			tenant_id, register_id, upd_number, upd_date, seller_company_id, buyer_company_id, function_code
		) VALUES ($1,$2,$3,CURRENT_DATE,$4,$5,'СЧФ'), ($6,$2,$7,CURRENT_DATE,$4,$5,'СЧФ')
	`, fix.TenantID, reg.ID, "UPD-OWN-"+reg.ID.String()[:8], fix.CarrierA, fix.BuyerID, fix.OtherTenantID, "UPD-FOREIGN-"+reg.ID.String()[:8]); err != nil {
		t.Fatalf("upd: %v", err)
	}

	_, err := env.registerRepo.GetByID(ctx, reg.ID, fix.OtherTenantID)
	assertNotFound(t, err)
	_, err = env.registerRepo.GetDetail(ctx, reg.ID, fix.OtherTenantID)
	assertNotFound(t, err)

	detail, err := env.registerRepo.GetDetail(ctx, reg.ID, fix.TenantID)
	if err != nil {
		t.Fatalf("own tenant detail: %v", err)
	}
	if len(detail.Items) != 1 || detail.Items[0].ShipmentID != ownShipment {
		t.Fatalf("own detail items = %+v", detail.Items)
	}
	if len(detail.ClosingDocumentPackages) != 1 || len(detail.Invoices) != 1 || len(detail.Acts) != 1 || len(detail.VATInvoices) != 1 || len(detail.UPDDocuments) != 1 {
		t.Fatalf("own children leaked or missing: packages=%d invoices=%d acts=%d vat=%d upd=%d",
			len(detail.ClosingDocumentPackages), len(detail.Invoices), len(detail.Acts), len(detail.VATInvoices), len(detail.UPDDocuments))
	}

	var ownItemID uuid.UUID
	err = env.pool.QueryRow(ctx, `
		SELECT id FROM billing.billing_register_items
		WHERE register_id = $1 AND shipment_id = $2 AND tenant_id = $3
	`, reg.ID, ownShipment, fix.TenantID).Scan(&ownItemID)
	if err != nil {
		t.Fatalf("own existing item: %v", err)
	}
	err = env.pool.QueryRow(ctx, `
		SELECT id FROM billing.billing_register_items
		WHERE register_id = $1 AND shipment_id = $2 AND tenant_id = $3
	`, reg.ID, ownShipment, fix.OtherTenantID).Scan(&ownItemID)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("foreign existingItem returned %v, err=%v", ownItemID, err)
	}

	before, err := env.registerRepo.GetByID(ctx, reg.ID, fix.TenantID)
	if err != nil {
		t.Fatalf("read totals: %v", err)
	}
	_, err = env.registerRepo.Calculate(ctx, reg.ID, fix.OtherTenantID, before.Version)
	assertNotFound(t, err)
	afterForeign, err := env.registerRepo.GetByID(ctx, reg.ID, fix.TenantID)
	if err != nil {
		t.Fatalf("reread totals: %v", err)
	}
	if afterForeign.TotalWithVAT != before.TotalWithVAT || afterForeign.Version != before.Version {
		t.Fatalf("foreign calculate changed register: before=%v/%d after=%v/%d",
			before.TotalWithVAT, before.Version, afterForeign.TotalWithVAT, afterForeign.Version)
	}
	calculated, err := env.registerRepo.Calculate(ctx, reg.ID, fix.TenantID, before.Version)
	if err != nil {
		t.Fatalf("own calculate: %v", err)
	}
	if calculated.TotalWithoutVAT != 100 || calculated.VATAmount != 20 || calculated.TotalWithVAT != 120 {
		t.Fatalf("own sum included foreign items: %+v", calculated)
	}

	serviceDetail, err := env.registers.GetByID(ctx, reg.ID, fix.TenantID, buyerActor(fix))
	if err != nil {
		t.Fatalf("matching actor: %v", err)
	}
	if serviceDetail.Register.ID != reg.ID {
		t.Fatalf("service returned %s", serviceDetail.Register.ID)
	}
	_, err = env.registers.GetByID(ctx, reg.ID, fix.TenantID, foreignBuyerActor(fix))
	assertForbidden(t, err)
	_, err = env.registers.GetByID(ctx, reg.ID, fix.OtherTenantID, buyerActor(fix))
	assertForbidden(t, err)
	foreignActor := buyerActor(fix)
	foreignActor.TenantID = fix.OtherTenantID
	_, err = env.registers.GetByID(ctx, reg.ID, fix.OtherTenantID, foreignActor)
	assertNotFound(t, err)
}

func assertNotFound(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected not found")
	}
	var appErr *apperrors.AppError
	if !errors.As(err, &appErr) || appErr.Code != apperrors.CodeNotFound {
		t.Fatalf("expected not found, got %v", err)
	}
}
