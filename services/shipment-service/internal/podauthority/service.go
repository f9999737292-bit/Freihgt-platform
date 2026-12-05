package podauthority

import (
	"context"
	"strings"

	"github.com/freight-platform/shared-go/writeauthority"
	"github.com/google/uuid"
)

type ActionQuery struct {
	OperatingTenantID  uuid.UUID
	ExecutionID        uuid.UUID
	ExecutionActionID  uuid.UUID
	AssertedShipmentID *uuid.UUID
}

type MintRequest struct {
	Operation                     writeauthority.Operation
	OperatingTenantID             uuid.UUID
	ExecutionID                   uuid.UUID
	ExecutionActionID             uuid.UUID
	AssertedShipmentID            *uuid.UUID
	AssertedActionVersion         *int
	AssertedDriverID              *uuid.UUID
	AssertedVehicleID             *uuid.UUID
	AssertedRelationshipVersionID *uuid.UUID
	Binding                       writeauthority.RequestBinding
	SuppliedHash                  string
}

type Issued struct {
	Token  string
	Claims writeauthority.GrantClaims
}

type Service struct {
	store  Store
	issuer *writeauthority.Issuer
}

func NewService(store Store, issuer *writeauthority.Issuer) *Service {
	return &Service{store: store, issuer: issuer}
}

func (s *Service) ProveParent(ctx context.Context, tenantID, shipmentID, companyID uuid.UUID) (ParentProof, error) {
	if s == nil || s.store == nil {
		return ParentProof{}, ErrUnavailable
	}
	facts, err := s.store.LoadParent(ctx, tenantID, shipmentID)
	if err != nil {
		return ParentProof{}, err
	}
	return evaluateParent(facts, companyID)
}

func (s *Service) ProveAction(ctx context.Context, q ActionQuery) (Proof, error) {
	if s == nil || s.store == nil {
		return Proof{}, ErrUnavailable
	}
	facts, err := s.store.LoadAction(ctx, q.OperatingTenantID, q.ExecutionID, q.ExecutionActionID)
	if err != nil {
		return Proof{}, err
	}
	proof, err := evaluate(facts)
	if err != nil {
		return Proof{}, err
	}
	if q.AssertedShipmentID != nil && *q.AssertedShipmentID != proof.ShipmentID {
		return Proof{}, deny(ReasonRequestBinding)
	}
	return proof, nil
}

func (s *Service) EvidencePresent(ctx context.Context, operatingTenantID, executionID, actionID uuid.UUID) (bool, error) {
	if s == nil || s.store == nil {
		return false, ErrUnavailable
	}
	return s.store.EvidencePresent(ctx, operatingTenantID, executionID, actionID)
}

// IssuePOD mints one new grant for one operation after a fresh proof read.
// An intent grant is a different operation and is never reused as complete.
// The token is for the trusted document-service hop only.
func (s *Service) IssuePOD(ctx context.Context, req MintRequest) (Issued, error) {
	if err := writeauthority.IssuerAllows(writeauthority.IssuerShipment, req.Operation); err != nil {
		return Issued{}, deny(ReasonOperationNotAllowed)
	}
	if s == nil || s.issuer == nil || s.store == nil {
		return Issued{}, ErrUnavailable
	}
	proof, err := s.ProveAction(ctx, ActionQuery{
		OperatingTenantID:  req.OperatingTenantID,
		ExecutionID:        req.ExecutionID,
		ExecutionActionID:  req.ExecutionActionID,
		AssertedShipmentID: req.AssertedShipmentID,
	})
	if err != nil {
		return Issued{}, err
	}
	if err := assertFresh(req, proof); err != nil {
		return Issued{}, err
	}
	hash, err := req.Binding.Hash()
	if err != nil || !validHash(hash) {
		return Issued{}, deny(ReasonRequestBinding)
	}
	if strings.TrimSpace(req.SuppliedHash) != "" && !strings.EqualFold(strings.TrimSpace(req.SuppliedHash), hash) {
		return Issued{}, deny(ReasonRequestBinding)
	}
	if strings.TrimSpace(req.Binding.IdempotencyKey) == "" {
		return Issued{}, deny(ReasonIdempotencyConflict)
	}
	binding := pinBinding(proof, req)
	actionID := proof.ExecutionActionID.String()
	token, claims, err := s.issuer.Issue(writeauthority.IssueInput{
		Subject:            proof.DriverID.String(),
		ActKind:            writeauthority.ActKindService,
		ActService:         writeauthority.ActServiceShipment,
		TenantID:           proof.DocumentTenantID.String(),
		CompanyID:          proof.OperatingCarrierCompanyID.String(),
		Operation:          req.Operation,
		ResourceType:       writeauthority.ResourceExecutionAction,
		ResourceID:         &actionID,
		ResourceBinding:    binding,
		RequestBindingHash: hash,
		TTL:                writeauthority.MaxTTL,
	})
	if err != nil {
		return Issued{}, ErrUnavailable
	}
	if claims.Operation != req.Operation || token == "" {
		return Issued{}, ErrUnavailable
	}
	return Issued{Token: token, Claims: claims}, nil
}

func assertFresh(req MintRequest, proof Proof) error {
	if req.AssertedActionVersion != nil && *req.AssertedActionVersion != proof.ActionVersion {
		return deny(ReasonIdempotencyConflict)
	}
	if req.AssertedDriverID != nil && *req.AssertedDriverID != proof.DriverID {
		return deny(ReasonIdempotencyConflict)
	}
	if req.AssertedVehicleID != nil && *req.AssertedVehicleID != proof.VehicleID {
		return deny(ReasonIdempotencyConflict)
	}
	if req.AssertedRelationshipVersionID != nil && *req.AssertedRelationshipVersionID != proof.RelationshipVersionID {
		return deny(ReasonIdempotencyConflict)
	}
	if req.Operation == writeauthority.OpPODActionContent || req.Operation == writeauthority.OpPODActionComplete {
		if strings.TrimSpace(req.Binding.ContentSHA256) == "" || req.Binding.ByteSize == nil || strings.TrimSpace(req.Binding.UploadIntentID) == "" || strings.TrimSpace(req.Binding.MIMEType) == "" {
			return deny(ReasonRequestBinding)
		}
	}
	return nil
}

func pinBinding(proof Proof, req MintRequest) map[string]any {
	binding := map[string]any{
		writeauthority.PinShipmentID:                proof.ShipmentID.String(),
		writeauthority.PinShipmentTenantID:          proof.ShipmentTenantID.String(),
		writeauthority.PinOperatingTenantID:         proof.OperatingTenantID.String(),
		writeauthority.PinDocumentTenantID:          proof.DocumentTenantID.String(),
		writeauthority.PinSourceCarrierCompanyID:    proof.SourceCarrierCompanyID.String(),
		writeauthority.PinOperatingCarrierCompanyID: proof.OperatingCarrierCompanyID.String(),
		writeauthority.PinExecutionID:               proof.ExecutionID.String(),
		writeauthority.PinExecutionActionID:         proof.ExecutionActionID.String(),
		writeauthority.PinExecutionStopID:           proof.ExecutionStopID.String(),
		writeauthority.PinCargoID:                   proof.CargoID.String(),
		writeauthority.PinDriverID:                  proof.DriverID.String(),
		writeauthority.PinVehicleID:                 proof.VehicleID.String(),
		writeauthority.PinActionVersion:             proof.ActionVersion,
		writeauthority.PinRevisionID:                proof.RevisionID.String(),
		writeauthority.PinRelationshipHeadID:        proof.RelationshipHeadID.String(),
		writeauthority.PinRelationshipVersionID:     proof.RelationshipVersionID.String(),
		writeauthority.PinIdempotencyKey:            req.Binding.IdempotencyKey,
	}
	if req.Operation == writeauthority.OpPODActionContent || req.Operation == writeauthority.OpPODActionComplete {
		binding[writeauthority.PinContentSHA256] = strings.ToLower(strings.TrimSpace(req.Binding.ContentSHA256))
		binding[writeauthority.PinByteSize] = *req.Binding.ByteSize
		binding[writeauthority.PinUploadIntentID] = strings.TrimSpace(req.Binding.UploadIntentID)
		binding[writeauthority.PinMimeType] = strings.TrimSpace(req.Binding.MIMEType)
	}
	return binding
}

func validHash(hash string) bool {
	if len(hash) != 64 {
		return false
	}
	for _, c := range hash {
		switch {
		case c >= '0' && c <= '9':
		case c >= 'a' && c <= 'f':
		default:
			return false
		}
	}
	return true
}
