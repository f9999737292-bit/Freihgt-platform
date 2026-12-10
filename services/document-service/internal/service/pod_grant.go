package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"

	"github.com/freight-platform/document-service/internal/domain"
	apperrors "github.com/freight-platform/document-service/internal/platform/errors"
	"github.com/freight-platform/document-service/internal/writegrant"
	"github.com/freight-platform/shared-go/writeauthority"
)

type podPinSet struct {
	ShipmentID        string
	ShipmentTenantID  string
	OperatingTenantID string
	DocumentTenantID  string
	ExecutionID       string
	ExecutionActionID string
	ExecutionStopID   string
	CargoID           string
	OwnerCompanyID    string
	AuthorDriverID    string
	AuthorCompanyID   string
}

func matchPODGrant(ctx context.Context, op writeauthority.Operation, pins podPinSet) error {
	verified, ok := writegrant.From(ctx)
	if !ok {
		if writegrant.Protected(ctx) {
			return apperrors.Forbidden("document write authority is unavailable")
		}
		return nil
	}
	if verified.Claims.Operation != op {
		return apperrors.Forbidden("document write operation is not authorized")
	}
	claims := verified.Claims
	pairs := [][2]string{
		{writeauthority.PinShipmentID, pins.ShipmentID},
		{writeauthority.PinShipmentTenantID, pins.ShipmentTenantID},
		{writeauthority.PinOperatingTenantID, pins.OperatingTenantID},
		{writeauthority.PinDocumentTenantID, pins.DocumentTenantID},
		{writeauthority.PinExecutionID, pins.ExecutionID},
		{writeauthority.PinExecutionActionID, pins.ExecutionActionID},
		{writeauthority.PinExecutionStopID, pins.ExecutionStopID},
		{writeauthority.PinCargoID, pins.CargoID},
		{writeauthority.PinOperatingCarrierCompanyID, pins.OwnerCompanyID},
		{writeauthority.PinSourceCarrierCompanyID, pins.AuthorCompanyID},
		{writeauthority.PinDriverID, pins.AuthorDriverID},
	}
	for _, pair := range pairs {
		if writegrant.Pin(claims, pair[0]) == "" || writegrant.Pin(claims, pair[0]) != pair[1] {
			return apperrors.Forbidden("document write resource is not authorized")
		}
	}
	if writegrant.Pin(claims, writeauthority.PinVehicleID) == "" ||
		writegrant.Pin(claims, writeauthority.PinActionVersion) == "" ||
		writegrant.Pin(claims, writeauthority.PinRevisionID) == "" ||
		writegrant.Pin(claims, writeauthority.PinRelationshipHeadID) == "" ||
		writegrant.Pin(claims, writeauthority.PinRelationshipVersionID) == "" {
		return apperrors.Forbidden("document write resource is not authorized")
	}
	if pins.DocumentTenantID != claims.TenantID || pins.OperatingTenantID != claims.TenantID || pins.OwnerCompanyID != claims.CompanyID {
		return apperrors.Forbidden("document write subject is not authorized")
	}
	if claims.ResourceID == nil || *claims.ResourceID != pins.ExecutionActionID {
		return apperrors.Forbidden("document write resource is not authorized")
	}
	return nil
}

func pinsFromIntentInput(in CreateActionPODIntentInput) podPinSet {
	return podPinSet{
		ShipmentID: in.ShipmentID.String(), ShipmentTenantID: in.ShipmentTenantID.String(),
		OperatingTenantID: in.OperatingTenantID.String(), DocumentTenantID: in.DocumentTenantID.String(),
		ExecutionID: in.ExecutionID.String(), ExecutionActionID: in.ExecutionActionID.String(),
		ExecutionStopID: in.ExecutionStopID.String(), CargoID: in.CargoID.String(),
		OwnerCompanyID: in.OwnerCompanyID.String(), AuthorDriverID: in.AuthorDriverID.String(),
		AuthorCompanyID: in.AuthorCompanyID.String(),
	}
}

func pinsFromIntent(in *domain.PODActionIntent) podPinSet {
	return podPinSet{
		ShipmentID: in.ShipmentID.String(), ShipmentTenantID: in.ShipmentTenantID.String(),
		OperatingTenantID: in.OperatingTenantID.String(), DocumentTenantID: in.DocumentTenantID.String(),
		ExecutionID: in.ExecutionID.String(), ExecutionActionID: in.ExecutionActionID.String(),
		ExecutionStopID: in.ExecutionStopID.String(), CargoID: in.CargoID.String(),
		OwnerCompanyID: in.OwnerCompanyID.String(), AuthorDriverID: in.AuthorDriverID.String(),
		AuthorCompanyID: in.AuthorCompanyID.String(),
	}
}

func hashObject(ctx context.Context, store interface {
	Get(context.Context, string) (io.ReadCloser, error)
}, objectKey string) (string, int64, error) {
	if store == nil {
		return "", 0, apperrors.Forbidden("actual file bytes are not available")
	}
	body, err := store.Get(ctx, objectKey)
	if err != nil {
		return "", 0, apperrors.Validation("stored object is not available", nil)
	}
	defer body.Close()
	hash := sha256.New()
	n, err := io.Copy(hash, body)
	if err != nil {
		return "", 0, apperrors.Validation("stored object is not available", nil)
	}
	return hex.EncodeToString(hash.Sum(nil)), n, nil
}
