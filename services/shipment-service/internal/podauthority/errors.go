package podauthority

import "errors"

const (
	ReasonAuthorityDenied          = "authority_denied"
	ReasonShipmentCancelled        = "shipment_cancelled"
	ReasonRelationshipRevoked      = "relationship_revoked"
	ReasonRelationshipVersionStale = "relationship_version_stale"
	ReasonRevisionInactive         = "revision_inactive"
	ReasonDriverMissing            = "driver_missing"
	ReasonVehicleMissing           = "vehicle_missing"
	ReasonCarrierMissing           = "carrier_missing"
	ReasonActionIneligible         = "action_ineligible"
	ReasonRequestBinding           = "request_binding"
	ReasonIdempotencyConflict      = "idempotency_conflict"
	ReasonOperationNotAllowed      = "operation_not_allowed"
)

var (
	ErrDenied      = errors.New("podauthority: denied")
	ErrUnavailable = errors.New("podauthority: unavailable")
	ErrConflict    = errors.New("podauthority: conflict")
)

type denyError struct {
	reason string
	base   error
}

func deny(reason string) error {
	base := ErrDenied
	if reason == ReasonIdempotencyConflict || reason == ReasonRequestBinding {
		base = ErrConflict
	}
	return denyError{reason: reason, base: base}
}

func (e denyError) Error() string { return e.reason }

func (e denyError) Unwrap() error { return e.base }

func Reason(err error) string {
	var target denyError
	if errors.As(err, &target) {
		return target.reason
	}
	return ""
}
