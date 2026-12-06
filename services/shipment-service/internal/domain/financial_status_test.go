package domain

import "testing"

func TestProtectedFinancialStatus(t *testing.T) {
	for _, status := range []string{
		ShipmentStatusDocumentsCompleted,
		ShipmentStatusReadyForBilling,
		ShipmentStatusIncludedInBillingRegister,
		ShipmentStatusFinanciallyClosed,
	} {
		if !ProtectedFinancialStatus(status) {
			t.Fatalf("%s is not protected", status)
		}
	}
	if ProtectedFinancialStatus(ShipmentStatusDeliveryConfirmed) || ProtectedFinancialStatus(ShipmentStatusDelivered) {
		t.Fatal("operational delivery statuses were treated as financial closeout")
	}
}
