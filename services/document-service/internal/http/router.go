package http

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/freight-platform/document-service/internal/http/handlers"
	apperrors "github.com/freight-platform/document-service/internal/platform/errors"
	"github.com/freight-platform/document-service/internal/platform/respond"
	"github.com/freight-platform/document-service/internal/service"
	"github.com/freight-platform/document-service/internal/writegrant"
	"github.com/freight-platform/shared-go/internalauth"
	"github.com/freight-platform/shared-go/metrics"
	"github.com/freight-platform/shared-go/observability"
	"github.com/freight-platform/shared-go/writeauthority"
)

const serviceName = "document-service"

func NewRouter(
	log *slog.Logger,
	db observability.DatabasePinger,
	documentSvc *service.DocumentService,
	signingSvc *service.SigningService,
	podSvc *service.PODUploadService,
	attachmentSvc *service.AttachmentService,
	shipperSvc *service.ShipperDocumentService,
	carrierSvc *service.CarrierDocumentService,
	actionSvc *service.PODActionEvidenceService,
	internalAuth internalauth.Config,
	authority *writegrant.Authority,
) http.Handler {
	documentHandler := handlers.NewDocumentHandler(documentSvc)
	signingHandler := handlers.NewSigningHandler(signingSvc)
	podHandler := handlers.NewPODUploadHandler(podSvc)
	attachmentHandler := handlers.NewAttachmentHandler(attachmentSvc)
	shipperHandler := handlers.NewShipperDocumentHandler(shipperSvc)
	carrierHandler := handlers.NewCarrierDocumentHandler(carrierSvc)

	r := chi.NewRouter()
	observability.Mount(r, observability.MountOptions{
		ServiceName: serviceName,
		Log:         log,
		Metrics:     metrics.New(serviceName),
		DB:          db,
	})

	denyWrite := handlers.DenyUnprovenDocumentWrite(internalAuth)
	allow := func(op writeauthority.Operation) func(http.Handler) http.Handler {
		if authority == nil {
			return denyWrite
		}
		return authority.Require(op)
	}
	r.Route("/v1/documents", func(r chi.Router) {
		r.With(allow(writeauthority.OpDocumentCreate)).Post("/", documentHandler.Create)
		r.Get("/", documentHandler.List)
		r.Get("/{id}", documentHandler.GetByID)
		r.With(denyWrite).Post("/{id}/versions", documentHandler.CreateVersion)
		r.With(allow(writeauthority.OpDocumentFileUpload)).Post("/{id}/files", documentHandler.AddFile)
		r.With(allow(writeauthority.OpDocumentAttachmentCreate)).Post("/{id}/attachments", attachmentHandler.Create)
		r.Get("/{id}/attachments/{attachmentId}", attachmentHandler.Get)
		r.Get("/{id}/attachments/{attachmentId}/content", attachmentHandler.Content)
		r.With(allow(writeauthority.OpDocumentAttachmentFinalize)).Post("/{id}/attachments/{attachmentId}/finalize", attachmentHandler.Finalize)
		r.With(denyWrite).Post("/{id}/attachments/{attachmentId}/signatures", attachmentHandler.AttachSignature)
		r.Get("/{id}/attachments/{attachmentId}/signatures/{signatureId}", attachmentHandler.GetSignature)
		r.With(allow(writeauthority.OpDocumentReadyForSigning)).Post("/{id}/ready-for-signing", documentHandler.ReadyForSigning)
		r.With(denyWrite).Post("/{id}/signing-sessions", signingHandler.CreateSession)
		r.Post("/{id}/signing-recovery", handlers.RejectSigningRecovery)
		r.With(allow(writeauthority.OpDocumentCancel)).Post("/{id}/cancel", documentHandler.Cancel)
		r.With(allow(writeauthority.OpDocumentArchive)).Post("/{id}/archive", documentHandler.Archive)
	})

	r.Route("/v1/shipper/documents", func(r chi.Router) {
		r.Get("/", shipperHandler.List)
		r.Get("/{documentId}", shipperHandler.Get)
		r.Get("/{documentId}/attachments", shipperHandler.ListAttachments)
		r.Get("/{documentId}/attachments/{attachmentId}", shipperHandler.GetAttachment)
		r.Get("/{documentId}/attachments/{attachmentId}/content", shipperHandler.Content)
	})

	r.Route("/v1/carrier/documents", func(r chi.Router) {
		r.Get("/", carrierHandler.List)
		r.Get("/{documentId}", carrierHandler.Get)
		r.Get("/{documentId}/attachments", carrierHandler.ListAttachments)
		r.Get("/{documentId}/attachments/{attachmentId}", carrierHandler.GetAttachment)
		r.Get("/{documentId}/attachments/{attachmentId}/content", carrierHandler.Content)
	})

	r.Route("/v1/signing-sessions", func(r chi.Router) {
		r.Get("/{id}", signingHandler.GetSession)
		r.With(denyWrite).Post("/{id}/signatures", signingHandler.AddSignature)
	})

	r.Route("/internal/v1/pod-uploads", func(r chi.Router) {
		r.With(denyWrite).Post("/", podHandler.CreateIntent)
		r.With(denyWrite).Put("/{uploadId}/content", podHandler.UploadContent)
		r.With(denyWrite).Post("/{uploadId}/complete", podHandler.Complete)
	})

	actionHandler := handlers.NewPODActionEvidenceHandler(actionSvc)
	podAllow := func(op writeauthority.Operation) func(http.Handler) http.Handler {
		if authority == nil {
			return func(http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					respond.Error(w, apperrors.Forbidden("document write authority is unavailable"))
				})
			}
		}
		return authority.Require(op)
	}
	r.Route("/internal/v1/pod-action-evidence", func(r chi.Router) {
		r.Use(internalAuth.Middleware)
		r.Use(handlers.RequireShipmentServiceCaller)
		r.With(podAllow(writeauthority.OpPODActionIntent)).Post("/upload-intents", actionHandler.CreateIntent)
		r.With(podAllow(writeauthority.OpPODActionContent)).Put("/upload-intents/{uploadId}/content", actionHandler.UploadContent)
		r.With(podAllow(writeauthority.OpPODActionComplete)).Post("/upload-intents/{uploadId}/complete", actionHandler.Complete)
		r.Get("/{operatingTenantId}/{executionId}/{executionActionId}", actionHandler.GetEvidence)
	})

	ownershipHandler := handlers.NewOwnershipHandlerFromEnv(documentSvc)
	r.Get("/internal/v1/documents/{documentId}/write-authority", ownershipHandler.Get)

	return r
}
