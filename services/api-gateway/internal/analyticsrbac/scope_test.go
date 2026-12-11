package analyticsrbac

import (
	"errors"
	"strings"
	"testing"
)

func TestResolvePolicyA(t *testing.T) {
	shipper := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	carrier := "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	other := "cccccccc-cccc-cccc-cccc-cccccccccccc"

	admin, err := Resolve([]string{"platform_admin"}, []Membership{{
		CompanyID:   carrier,
		CompanyType: "CARRIER",
		RoleCodes:   []string{"CARRIER_DISPATCHER"},
	}})
	if err != nil || admin.Kind != ScopeTenant || admin.CompanyID != "" {
		t.Fatalf("platform admin scope=%+v err=%v", admin, err)
	}

	// AN-SEC-003: carrier roles are denied. The previous carrier-success result
	// is an intentional 0.4F policy change. AllowRead is not this grant.
	carrierDenied, err := Resolve(nil, []Membership{{
		CompanyID:   strings.ToUpper(carrier),
		CompanyType: "carrier",
		RoleCodes:   []string{"carrier_dispatcher"},
	}, {
		CompanyID:   carrier,
		CompanyType: "CARRIER",
		RoleCodes:   []string{"CARRIER_ACCOUNTANT"},
	}})
	if !errors.Is(err, ErrScopeUnavailable) || carrierDenied != (Scope{}) {
		t.Fatalf("carrier scope=%+v err=%v", carrierDenied, err)
	}

	shipperScope, err := Resolve([]string{"SHIPPER_ADMIN"}, []Membership{{
		CompanyID:   shipper,
		CompanyType: "SHIPPER",
		RoleCodes:   []string{"SHIPPER_LOGIST"},
	}})
	if err != nil || shipperScope.Kind != ScopeShipper || shipperScope.CompanyID != shipper {
		t.Fatalf("shipper scope=%+v err=%v", shipperScope, err)
	}

	denied := []struct {
		name        string
		roles       []string
		memberships []Membership
	}{
		{name: "no membership", roles: []string{"PROCUREMENT_MANAGER", "FORWARDER_MANAGER", "FINANCE_MANAGER", "DRIVER"}},
		{name: "driver on carrier", memberships: []Membership{{CompanyID: carrier, CompanyType: "CARRIER", RoleCodes: []string{"DRIVER"}}}},
		{name: "forwarder company", memberships: []Membership{{CompanyID: shipper, CompanyType: "FORWARDER", RoleCodes: []string{"FORWARDER_MANAGER"}}}},
		{name: "AN-SEC-003 two carriers", memberships: []Membership{
			{CompanyID: carrier, CompanyType: "CARRIER", RoleCodes: []string{"CARRIER_ADMIN"}},
			{CompanyID: other, CompanyType: "CARRIER", RoleCodes: []string{"CARRIER_ADMIN"}},
		}},
		{name: "AN-SEC-019 procurement on shipper company", memberships: []Membership{{CompanyID: shipper, CompanyType: "SHIPPER", RoleCodes: []string{"PROCUREMENT_MANAGER"}}}},
		{name: "AN-SEC-010 withdrawn shipper role", memberships: []Membership{{CompanyID: shipper, CompanyType: "SHIPPER", RoleCodes: []string{"DRIVER"}}}},
		{name: "AN-SEC-020 two shipper companies", memberships: []Membership{
			{CompanyID: shipper, CompanyType: "SHIPPER", RoleCodes: []string{"SHIPPER_ADMIN"}},
			{CompanyID: other, CompanyType: "SHIPPER", RoleCodes: []string{"SHIPPER_LOGIST"}},
		}},
		{name: "malformed only", memberships: []Membership{{CompanyID: "not-a-company", CompanyType: "SHIPPER", RoleCodes: []string{"SHIPPER_ADMIN"}}}},
		{name: "company platform admin", memberships: []Membership{{CompanyID: carrier, CompanyType: "CARRIER", RoleCodes: []string{"PLATFORM_ADMIN"}}}},
	}
	// A carrier membership does not qualify, so it does not deny the one shipper company.
	alongside, err := Resolve(nil, []Membership{
		{CompanyID: shipper, CompanyType: "SHIPPER", RoleCodes: []string{"SHIPPER_ADMIN"}},
		{CompanyID: carrier, CompanyType: "CARRIER", RoleCodes: []string{"CARRIER_ADMIN"}},
	})
	if err != nil || alongside.Kind != ScopeShipper || alongside.CompanyID != shipper {
		t.Fatalf("shipper beside a non-qualifying carrier scope=%+v err=%v", alongside, err)
	}
	sameCompany, err := Resolve(nil, []Membership{
		{CompanyID: shipper, CompanyType: "SHIPPER", RoleCodes: []string{"SHIPPER_ADMIN"}},
		{CompanyID: shipper, CompanyType: "CARRIER", RoleCodes: []string{"CARRIER_ADMIN"}},
	})
	if err != nil || sameCompany.Kind != ScopeShipper || sameCompany.CompanyID != shipper {
		t.Fatalf("non-qualifying carrier type scope=%+v err=%v", sameCompany, err)
	}

	for _, tt := range denied {
		t.Run(tt.name, func(t *testing.T) {
			scope, err := Resolve(tt.roles, tt.memberships)
			if !errors.Is(err, ErrScopeUnavailable) || scope != (Scope{}) {
				t.Fatalf("scope=%+v err=%v", scope, err)
			}
			if strings.Contains(err.Error(), shipper) || strings.Contains(err.Error(), carrier) || strings.Contains(err.Error(), other) {
				t.Fatalf("scope error disclosed a company id: %v", err)
			}
		})
	}
}
