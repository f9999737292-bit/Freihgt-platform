package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	apperrors "github.com/freight-platform/shipment-service/internal/platform/errors"
	"github.com/freight-platform/shipment-service/internal/platform/respond"
	"github.com/freight-platform/shipment-service/internal/podauthority"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type PODAuthorityHandler struct {
	svc *podauthority.Service
}

func NewPODAuthorityHandler(svc *podauthority.Service) *PODAuthorityHandler {
	return &PODAuthorityHandler{svc: svc}
}

func (h *PODAuthorityHandler) Parent(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.svc == nil {
		respond.Error(w, unavailable())
		return
	}
	tenantID, err := uuid.Parse(strings.TrimSpace(r.Header.Get("X-Tenant-ID")))
	if err != nil {
		respond.Error(w, apperrors.Validation("tenant is required", nil))
		return
	}
	shipmentID, err := uuid.Parse(strings.TrimSpace(chi.URLParam(r, "shipmentId")))
	if err != nil {
		respond.Error(w, apperrors.Validation("shipment id is invalid", nil))
		return
	}
	companyID, err := uuid.Parse(strings.TrimSpace(r.URL.Query().Get("company_id")))
	if err != nil {
		respond.Error(w, apperrors.Validation("company_id is required", nil))
		return
	}
	proof, err := h.svc.ProveParent(r.Context(), tenantID, shipmentID, companyID)
	if err != nil {
		respond.Error(w, mapAuthorityError(err))
		return
	}
	respond.JSON(w, http.StatusOK, proof)
}

type proofRequest struct {
	OperatingTenantID string `json:"operating_tenant_id"`
	ExecutionID       string `json:"execution_id"`
	ExecutionActionID string `json:"execution_action_id"`
	ShipmentID        string `json:"shipment_id"`
}

func (h *PODAuthorityHandler) Proof(w http.ResponseWriter, r *http.Request) {
	if h == nil || h.svc == nil {
		respond.Error(w, unavailable())
		return
	}
	var body proofRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		respond.Error(w, apperrors.Validation("request body is invalid", nil))
		return
	}
	operating, err := uuid.Parse(strings.TrimSpace(body.OperatingTenantID))
	if err != nil {
		respond.Error(w, apperrors.Validation("operating_tenant_id is invalid", nil))
		return
	}
	executionID, err := uuid.Parse(strings.TrimSpace(body.ExecutionID))
	if err != nil {
		respond.Error(w, apperrors.Validation("execution_id is invalid", nil))
		return
	}
	actionID, err := uuid.Parse(strings.TrimSpace(body.ExecutionActionID))
	if err != nil {
		respond.Error(w, apperrors.Validation("execution_action_id is invalid", nil))
		return
	}
	query := podauthority.ActionQuery{
		OperatingTenantID: operating,
		ExecutionID:       executionID,
		ExecutionActionID: actionID,
	}
	if strings.TrimSpace(body.ShipmentID) != "" {
		shipmentID, parseErr := uuid.Parse(strings.TrimSpace(body.ShipmentID))
		if parseErr != nil {
			respond.Error(w, apperrors.Validation("shipment_id is invalid", nil))
			return
		}
		query.AssertedShipmentID = &shipmentID
	}
	proof, err := h.svc.ProveAction(r.Context(), query)
	if err != nil {
		respond.Error(w, mapAuthorityError(err))
		return
	}
	respond.JSON(w, http.StatusOK, proof)
}

func LegacyPODClosed(w http.ResponseWriter, _ *http.Request) {
	respond.Error(w, &apperrors.AppError{
		Code:    apperrors.CodeNotFound,
		Message: "legacy pod upload route is closed",
		Details: map[string]any{"reason": "legacy_pod_closed"},
	})
}

func mapAuthorityError(err error) *apperrors.AppError {
	if err == nil {
		return unavailable()
	}
	reason := podauthority.Reason(err)
	switch {
	case errors.Is(err, podauthority.ErrConflict):
		return &apperrors.AppError{Code: apperrors.CodeConflict, Message: "authority conflict", Details: map[string]any{"reason": reason}}
	case errors.Is(err, podauthority.ErrDenied):
		return &apperrors.AppError{Code: apperrors.CodeForbidden, Message: "authority denied", Details: map[string]any{"reason": reason}}
	default:
		return unavailable()
	}
}

func unavailable() *apperrors.AppError {
	return &apperrors.AppError{Code: apperrors.CodeUnavailable, Message: "authority unavailable", Details: map[string]any{"reason": "authority_unavailable"}}
}
