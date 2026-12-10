package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/freight-platform/shipment-service/internal/domain"
)

func TestOperationsAnalyticsSourceStatementIsOneRead(t *testing.T) {
	sql := strings.ToLower(OperationsAnalyticsSourceStatement)
	if strings.Contains(sql, ";") {
		t.Fatal("statement must be a single query")
	}
	for _, forbidden := range []string{"insert ", "update ", "delete ", "merge ", "alter ", "create ", "drop "} {
		if strings.Contains(sql, forbidden) {
			t.Fatalf("write or DDL keyword %q", forbidden)
		}
	}
	for _, required := range []string{
		"from transport.shipments",
		"where tenant_id = $1",
		"deleted_at is null",
		"planned_pickup_at is not null",
		"actual_pickup_at is not null",
		"actual_pickup_at <= planned_pickup_at",
		"planned_delivery_at is not null",
		"actual_delivery_at is not null",
		"actual_delivery_at <= planned_delivery_at",
		"carrier_company_id is not null",
		"group by carrier_company_id",
		"from transport.delivery_disposition_cases",
		"where operating_tenant_id = $1",
		"disposition_type = '" + strings.ToLower(domain.DispositionReturnToOrigin) + "'",
		"disposition_type = '" + strings.ToLower(domain.DispositionRedirect) + "'",
	} {
		if !strings.Contains(sql, required) {
			t.Fatalf("missing %q", required)
		}
	}
	for _, absent := range []string{
		"ops_shipments_total",
		"ops_on_time_delivery",
		"ops_return_cases",
		"ops_redirect_cases",
		"definitionversion",
		"otif",
		"latepickupcount",
		"latedeliverycount",
		"late_pickup_count",
		"late_delivery_count",
		"time.now",
		"max(updated_at)",
		"max(created_at)",
	} {
		if strings.Contains(sql, absent) {
			t.Fatalf("source statement contains %q", absent)
		}
	}
	if strings.Contains(sql, "hold_pending_disposition") {
		t.Fatal("hold cases must not be selected")
	}
}

func TestOperationsAnalyticsCompanyScopeStatementDoesNotReadCases(t *testing.T) {
	sql := strings.ToLower(OperationsAnalyticsCompanyScopeStatement)
	if strings.Contains(sql, ";") {
		t.Fatal("statement must be a single query")
	}
	for _, required := range []string{
		"from transport.shipments",
		"where tenant_id = $1",
		"shipper_company_id = $3::uuid",
		"$2::text = 'shipper'",
		"carrier_company_id is not null",
		"group by carrier_company_id",
	} {
		if !strings.Contains(sql, required) {
			t.Fatalf("missing %q", required)
		}
	}
	for _, forbidden := range []string{
		"carrier_company_id = $3::uuid",
		"$2::text = 'carrier'",
	} {
		if strings.Contains(sql, forbidden) {
			t.Fatalf("unreachable carrier predicate %q", forbidden)
		}
	}
	if strings.Contains(sql, "delivery_disposition_cases") {
		t.Fatal("company scope must not read disposition cases")
	}
}

type denyQuery struct{}

func (denyQuery) QueryRow(context.Context, string, ...any) pgx.Row {
	panic("carrier scope must not query")
}

func TestCarrierScopeDoesNotQuery(t *testing.T) {
	repo := NewOperationsAnalyticsSourceRepository(denyQuery{})
	_, err := repo.OperationsFoundation(context.Background(), uuid.New(), domain.AnalyticsReadScope{
		Kind:      domain.AnalyticsScopeCarrier,
		CompanyID: uuid.New(),
	})
	if err == nil || !strings.Contains(err.Error(), "analytics company scope is not available") {
		t.Fatalf("err=%v", err)
	}
}
