package http

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"

	"github.com/freight-platform/api-gateway/internal/analytics"
	"github.com/freight-platform/api-gateway/internal/billingrbac"
	"github.com/freight-platform/api-gateway/internal/bnorbac"
	"github.com/freight-platform/api-gateway/internal/companycontext"
	"github.com/freight-platform/api-gateway/internal/companyrbac"
	"github.com/freight-platform/api-gateway/internal/config"
	"github.com/freight-platform/api-gateway/internal/contractrates"
	"github.com/freight-platform/api-gateway/internal/controltower"
	"github.com/freight-platform/api-gateway/internal/document"
	"github.com/freight-platform/api-gateway/internal/driver"
	"github.com/freight-platform/api-gateway/internal/executionrbac"
	"github.com/freight-platform/api-gateway/internal/fleetrbac"
	"github.com/freight-platform/api-gateway/internal/freightcost"
	"github.com/freight-platform/api-gateway/internal/freightcostrbac"
	gwmiddleware "github.com/freight-platform/api-gateway/internal/http/middleware"
	"github.com/freight-platform/api-gateway/internal/identityguard"
	"github.com/freight-platform/api-gateway/internal/paymentrbac"
	apperrors "github.com/freight-platform/api-gateway/internal/platform/errors"
	"github.com/freight-platform/api-gateway/internal/platform/respond"
	"github.com/freight-platform/api-gateway/internal/ratesrbac"
	"github.com/freight-platform/api-gateway/internal/rfxrbac"
	"github.com/freight-platform/api-gateway/internal/settlementrbac"
	"github.com/freight-platform/api-gateway/internal/shipmentevents"
	"github.com/freight-platform/api-gateway/internal/shipmentrbac"
	"github.com/freight-platform/api-gateway/internal/tracking"
	"github.com/freight-platform/api-gateway/internal/transportorderrbac"
	"github.com/freight-platform/api-gateway/internal/writeauthorityissuer"
	"github.com/freight-platform/shared-go/clientip"
	"github.com/freight-platform/shared-go/integrationauth"
	"github.com/freight-platform/shared-go/metrics"
	sharedmiddleware "github.com/freight-platform/shared-go/middleware"
	"github.com/freight-platform/shared-go/observability"
	sharedpprof "github.com/freight-platform/shared-go/pprof"
)

const serviceName = "api-gateway"

func NewRouter(log *slog.Logger, cfg config.Config, proxy *ProxyHandler, controlTower *controltower.Handler, shipmentEvents *shipmentevents.Handler, trackingHandler *tracking.Handler, driverHandler *driver.Handler) http.Handler {
	metricsCollector := metrics.New(serviceName)

	clientIPResolver := clientip.NewResolver(cfg.TrustedProxyNetworks)

	r := chi.NewRouter()
	r.Use(sharedmiddleware.RequestID)
	r.Use(clientip.CapturePeerMiddleware)
	r.Use(clientip.StripSpoofableForwardedHeaders(clientIPResolver))
	r.Use(chimiddleware.RealIP)
	// CP-02B A1: never trust client-supplied write grants at the gateway entry boundary.
	r.Use(writeauthorityissuer.ClientGrantStripMiddleware)
	r.Use(sharedmiddleware.Recover(log, serviceName))
	r.Use(sharedmiddleware.AccessLog(log, serviceName))
	r.Use(metricsCollector.Middleware)
	r.Use(gwmiddleware.MaxBodySize(cfg.MaxRequestBodyBytes))
	r.Use(gwmiddleware.RateLimit(cfg.RateLimitEnabled, cfg.RateLimitRPS, cfg.RateLimitBurst, serviceName, clientIPResolver))
	r.Use(gwmiddleware.CORS(cfg.CORSAllowedOrigins))
	integrationJWT := integrationauth.NewJWTService(cfg.IntegrationJWTSecret, integrationauth.TokenTTL)
	if proxy != nil {
		proxy.clientIPResolver = clientIPResolver
	}
	r.Use(identityguard.New(cfg.JWTSecret, identityguard.NewHTTPVerifier(cfg.Services.Identity)).Middleware)
	r.Use(gwmiddleware.AuthWithIntegrationSupport(cfg.AuthEnabled, cfg.JWTSecret, integrationJWT, nil))
	r.Use(gwmiddleware.IntegrationAuth(gwmiddleware.IntegrationAuthConfig{
		Enabled:              cfg.IntegrationAuthEnabled,
		IntegrationJWTSecret: cfg.IntegrationJWTSecret,
		IdentityInternalURL:  cfg.Services.Identity,
		InternalServiceToken: cfg.InternalServiceToken,
		RateLimiter:          integrationauth.NewPrincipalRateLimiter(cfg.IntegrationRateLimitPerMin, time.Minute),
		ClientIPResolver:     clientIPResolver,
	}))

	sharedpprof.Mount(r)

	r.Get("/health", observability.HealthHandler(serviceName))
	r.Get("/ready", func(w http.ResponseWriter, req *http.Request) {
		status, httpStatus, services := ReadyStatus(req.Context(), cfg)
		respond.JSON(w, httpStatus, map[string]any{
			"status":   status,
			"services": services,
		})
	})
	r.Handle("/metrics", metricsCollector.Handler())

	r.Get("/routes", func(w http.ResponseWriter, _ *http.Request) {
		items := make([]map[string]string, 0, len(proxy.Routes()))
		for _, route := range proxy.Routes() {
			items = append(items, map[string]string{
				"prefix":  route.Prefix,
				"service": route.Service,
				"target":  RouteTarget(route),
			})
		}
		respond.JSON(w, http.StatusOK, map[string]any{"routes": items})
	})

	openAPI := NewOpenAPIHandler(cfg.OpenAPIDir)
	openAPI.RegisterRoutes(r)

	if controlTower != nil {
		r.Get("/api/v1/control-tower/summary", controlTower.Summary)
		r.Post("/api/v1/control-tower/critical-events/{eventId}/acknowledge", controlTower.AcknowledgeCriticalEvent)
		r.Post("/api/v1/control-tower/critical-events/{eventId}/assign", controlTower.AssignCriticalEvent)
		r.Post("/api/v1/control-tower/critical-events/{eventId}/resolve", controlTower.ResolveCriticalEvent)
		r.Post("/api/v1/control-tower/critical-events/{eventId}/reopen", controlTower.ReopenCriticalEvent)
		r.Patch("/api/v1/control-tower/critical-events/{eventId}/exception", controlTower.UpdateCriticalEventException)
		r.Get("/api/v1/control-tower/critical-events/{eventId}/actions", controlTower.GetCriticalEventActions)
		r.Get("/api/v1/control-tower/risks", controlTower.ListRisks)
		r.Get("/api/v1/control-tower/risks/{riskId}", controlTower.GetRisk)
		r.Post("/api/v1/control-tower/risks/{riskId}/acknowledge", controlTower.AcknowledgeRisk)
		r.Post("/api/v1/control-tower/risks/{riskId}/mitigate", controlTower.MitigateRisk)
		r.Get("/api/v1/control-tower/work-items", controlTower.ListWorkItems)
		r.Get("/api/v1/control-tower/work-items/{itemType}/{itemId}", controlTower.GetWorkItem)
		r.Post("/api/v1/control-tower/work-items/{itemType}/{itemId}/claim", controlTower.ClaimWorkItem)
		r.Post("/api/v1/control-tower/work-items/{itemType}/{itemId}/assign", controlTower.AssignWorkItem)
		r.Post("/api/v1/control-tower/work-items/{itemType}/{itemId}/unassign", controlTower.UnassignWorkItem)
		r.Post("/api/v1/control-tower/work-items/bulk-action", controlTower.BulkWorkItemsAction)
		r.Get("/api/v1/control-tower/workload", controlTower.GetWorkload)
		r.Get("/api/v1/control-tower/views", controlTower.ListSavedViews)
		r.Post("/api/v1/control-tower/views", controlTower.CreateSavedView)
		r.Patch("/api/v1/control-tower/views/{viewId}", controlTower.UpdateSavedView)
		r.Delete("/api/v1/control-tower/views/{viewId}", controlTower.DeleteSavedView)
		r.Post("/api/v1/control-tower/views/{viewId}/set-default", controlTower.SetDefaultSavedView)
		r.Get("/api/v1/control-tower/handoffs", controlTower.ListHandoffs)
		r.Post("/api/v1/control-tower/handoffs", controlTower.CreateHandoff)
		r.Get("/api/v1/control-tower/handoffs/{handoffId}", controlTower.GetHandoff)

		r.Get("/api/v1/control-tower/cases/kpi", controlTower.GetCaseKPI)
		r.Get("/api/v1/control-tower/cases/duplicates", controlTower.FindCaseDuplicates)
		r.Get("/api/v1/control-tower/cases", controlTower.ListCases)
		r.Post("/api/v1/control-tower/cases", controlTower.CreateCase)
		r.Get("/api/v1/control-tower/cases/{caseId}", controlTower.GetCase)
		r.Patch("/api/v1/control-tower/cases/{caseId}", controlTower.UpdateCase)
		r.Post("/api/v1/control-tower/cases/{caseId}/claim", controlTower.ClaimCase)
		r.Post("/api/v1/control-tower/cases/{caseId}/assign", controlTower.AssignCase)
		r.Post("/api/v1/control-tower/cases/{caseId}/unassign", controlTower.UnassignCase)
		r.Post("/api/v1/control-tower/cases/{caseId}/links", controlTower.AddCaseLink)
		r.Delete("/api/v1/control-tower/cases/{caseId}/links/{linkId}", controlTower.RemoveCaseLink)
		r.Post("/api/v1/control-tower/cases/{caseId}/notes", controlTower.CreateCaseNote)
		r.Patch("/api/v1/control-tower/cases/{caseId}/notes/{noteId}", controlTower.UpdateCaseNote)
		r.Post("/api/v1/control-tower/cases/{caseId}/actions", controlTower.CreateCaseAction)
		r.Patch("/api/v1/control-tower/cases/{caseId}/actions/{actionId}", controlTower.UpdateCaseAction)
		r.Post("/api/v1/control-tower/cases/{caseId}/actions/{actionId}/complete", controlTower.CompleteCaseAction)
		r.Post("/api/v1/control-tower/cases/{caseId}/decisions", controlTower.CreateCaseDecision)
		r.Post("/api/v1/control-tower/cases/{caseId}/resolve", controlTower.ResolveCase)
		r.Post("/api/v1/control-tower/cases/{caseId}/close", controlTower.CloseCase)
		r.Post("/api/v1/control-tower/cases/{caseId}/reopen", controlTower.ReopenCase)
		r.Get("/api/v1/control-tower/cases/{caseId}/timeline", controlTower.GetCaseTimeline)
		r.Post("/api/v1/control-tower/cases/{caseId}/participants", controlTower.AddCaseParticipant)
		r.Patch("/api/v1/control-tower/cases/{caseId}/participants/{userId}", controlTower.UpdateCaseParticipant)
		r.Delete("/api/v1/control-tower/cases/{caseId}/participants/{userId}", controlTower.RemoveCaseParticipant)

		r.Get("/api/v1/control-tower/automation/kpi", controlTower.GetAutomationKPI)
		r.Get("/api/v1/control-tower/automation/rules", controlTower.ListAutomationRules)
		r.Post("/api/v1/control-tower/automation/rules", controlTower.CreateAutomationRule)
		r.Get("/api/v1/control-tower/automation/rules/{ruleId}", controlTower.GetAutomationRule)
		r.Patch("/api/v1/control-tower/automation/rules/{ruleId}", controlTower.UpdateAutomationRule)
		r.Post("/api/v1/control-tower/automation/rules/{ruleId}/activate", controlTower.ActivateAutomationRule)
		r.Post("/api/v1/control-tower/automation/rules/{ruleId}/disable", controlTower.DisableAutomationRule)
		r.Post("/api/v1/control-tower/automation/rules/{ruleId}/retire", controlTower.RetireAutomationRule)
		r.Post("/api/v1/control-tower/automation/rules/{ruleId}/dry-run", controlTower.DryRunAutomationRule)
		r.Get("/api/v1/control-tower/automation/recommendations", controlTower.ListRecommendations)
		r.Get("/api/v1/control-tower/automation/recommendations/{recommendationId}", controlTower.GetRecommendation)
		r.Post("/api/v1/control-tower/automation/recommendations/{recommendationId}/accept", controlTower.AcceptRecommendation)
		r.Post("/api/v1/control-tower/automation/recommendations/{recommendationId}/dismiss", controlTower.DismissRecommendation)
		r.Get("/api/v1/control-tower/playbooks", controlTower.ListPlaybooks)
		r.Post("/api/v1/control-tower/playbooks", controlTower.CreatePlaybook)
		r.Get("/api/v1/control-tower/playbooks/{playbookId}", controlTower.GetPlaybook)
		r.Patch("/api/v1/control-tower/playbooks/{playbookId}", controlTower.UpdatePlaybook)
		r.Get("/api/v1/control-tower/playbook-executions", controlTower.ListPlaybookExecutions)
		r.Get("/api/v1/control-tower/playbook-executions/{executionId}", controlTower.GetPlaybookExecution)
		r.Post("/api/v1/control-tower/playbook-executions/{executionId}/start", controlTower.StartPlaybookExecution)
		r.Post("/api/v1/control-tower/playbook-executions/{executionId}/complete", controlTower.CompletePlaybookExecution)
		r.Post("/api/v1/control-tower/playbook-executions/{executionId}/cancel", controlTower.CancelPlaybookExecution)
		r.Post("/api/v1/control-tower/playbook-executions/{executionId}/steps/{stepId}/start", controlTower.StartPlaybookExecutionStep)
		r.Post("/api/v1/control-tower/playbook-executions/{executionId}/steps/{stepId}/complete", controlTower.CompletePlaybookExecutionStep)
		r.Post("/api/v1/control-tower/playbook-executions/{executionId}/steps/{stepId}/skip", controlTower.SkipPlaybookExecutionStep)
	}

	if shipmentEvents != nil {
		r.Get("/api/v1/shipments/{shipmentId}/events", shipmentEvents.Events)
	}

	carrierCompany := companycontext.NewEnforcer(cfg)
	if trackingHandler != nil {
		r.Get("/api/v1/shipments/{shipmentId}/tracking", carrierCompany.RequireOperatorShipmentRead(http.HandlerFunc(trackingHandler.GetCurrent)))
		r.Get("/api/v1/shipments/{shipmentId}/tracking/locations", carrierCompany.RequireOperatorShipmentRead(http.HandlerFunc(trackingHandler.ListLocations)))
		r.Get("/api/v1/shipments/{shipmentId}/eta", carrierCompany.RequireOperatorShipmentRead(http.HandlerFunc(trackingHandler.GetETA)))
		r.Get("/api/v1/shipments/{shipmentId}/eta/history", carrierCompany.RequireOperatorShipmentRead(http.HandlerFunc(trackingHandler.ListETAHistory)))
		r.Get("/api/v1/shipments/{shipmentId}/slots", carrierCompany.RequireOperatorShipmentRead(http.HandlerFunc(trackingHandler.GetSlots)))
		r.Get("/api/v1/shipments/{shipmentId}/slots/history", carrierCompany.RequireOperatorShipmentRead(http.HandlerFunc(trackingHandler.ListSlotHistory)))
		r.Get("/api/v1/shipper/shipments/{id}/tracking", carrierCompany.RequireShipperRead(http.HandlerFunc(trackingHandler.GetShipperTracking)))
		r.Get("/api/v1/shipper/shipments/{id}/tracking/locations", carrierCompany.RequireShipperRead(http.HandlerFunc(trackingHandler.ListShipperLocations)))
		r.Get("/api/v1/shipper/shipments/{id}/eta", carrierCompany.RequireShipperRead(http.HandlerFunc(trackingHandler.GetShipperETA)))
		r.Get("/api/v1/shipper/shipments/{id}/eta/history", carrierCompany.RequireShipperRead(http.HandlerFunc(trackingHandler.ListShipperETAHistory)))
		r.Get("/api/v1/shipper/shipments/{id}/slots", carrierCompany.RequireShipperRead(http.HandlerFunc(trackingHandler.GetShipperSlots)))
		r.Get("/api/v1/shipper/shipments/{id}/slots/history", carrierCompany.RequireShipperRead(http.HandlerFunc(trackingHandler.ListShipperSlotHistory)))
		r.Get("/api/v1/carrier/shipments/{shipmentId}/tracking", carrierCompany.RequireCarrierRead(companycontext.SelectCarrierCompany, http.HandlerFunc(trackingHandler.GetCarrierTracking)))
		r.Get("/api/v1/carrier/shipments/{shipmentId}/tracking/locations", carrierCompany.RequireCarrierRead(companycontext.SelectCarrierCompany, http.HandlerFunc(trackingHandler.ListCarrierLocations)))
		r.Get("/api/v1/carrier/shipments/{shipmentId}/eta", carrierCompany.RequireCarrierRead(companycontext.SelectCarrierCompany, http.HandlerFunc(trackingHandler.GetCarrierETA)))
		r.Get("/api/v1/carrier/shipments/{shipmentId}/eta/history", carrierCompany.RequireCarrierRead(companycontext.SelectCarrierCompany, http.HandlerFunc(trackingHandler.ListCarrierETAHistory)))
		r.Get("/api/v1/carrier/shipments/{shipmentId}/slots", carrierCompany.RequireCarrierRead(companycontext.SelectCarrierCompany, http.HandlerFunc(trackingHandler.GetCarrierSlots)))
		r.Get("/api/v1/carrier/shipments/{shipmentId}/slots/history", carrierCompany.RequireCarrierRead(companycontext.SelectCarrierCompany, http.HandlerFunc(trackingHandler.ListCarrierSlotHistory)))
	}

	if driverHandler != nil {
		r.Get("/api/v1/driver/me", driverHandler.GetMe)
		r.Get("/api/v1/driver/me/shipments", driverHandler.ListShipments)
		r.Get("/api/v1/driver/me/shipments/{shipmentId}", driverHandler.GetShipment)
		r.Post("/api/v1/driver/me/shipments/{shipmentId}/events", driverHandler.RecordEvent)
		r.Post("/api/v1/driver/me/shipments/{shipmentId}/exceptions", driverHandler.ReportException)
		r.Post("/api/v1/driver/me/shipments/{shipmentId}/delays", driverHandler.ReportDelay)
		r.Post("/api/v1/driver/me/shipments/{shipmentId}/locations", driverHandler.IngestLocation)
		r.Post("/api/v1/driver/me/shipments/{shipmentId}/pod/uploads", driverHandler.InitiatePODUpload)
		r.Put("/api/v1/driver/me/shipments/{shipmentId}/pod/uploads/{uploadId}/content", driverHandler.UploadPODContent)
		r.Post("/api/v1/driver/me/shipments/{shipmentId}/pod/uploads/{uploadId}/complete", driverHandler.CompletePODUpload)
		r.Get("/api/v1/driver/me/stops", driverHandler.ListStops)
		r.Post("/api/v1/driver/me/stops/{stopId}/arrive", driverHandler.ArriveStop)
		r.Post("/api/v1/driver/me/stops/{stopId}/start-service", driverHandler.StartStopService)
		r.Post("/api/v1/driver/me/stops/{stopId}/complete", driverHandler.CompleteStop)
		r.Post("/api/v1/driver/me/stops/{stopId}/actions/{actionId}/confirm", driverHandler.ConfirmStopAction)
		r.Post("/api/v1/driver/me/stops/{stopId}/actions/{actionId}/fail", driverHandler.FailStopAction)
		r.Post("/api/v1/driver/me/stops/{stopId}/actions/{actionId}/delivery-disposition", driverHandler.ReportDeliveryDisposition)
		r.Get("/api/v1/driver/me/tasks", driverHandler.ListTasks)
		r.Get("/api/v1/driver/me/tasks/{taskId}", driverHandler.GetTask)
		r.Post("/api/v1/driver/me/tasks/{taskId}/read", driverHandler.MarkTaskRead)
		r.Post("/api/v1/driver/me/tasks/{taskId}/acknowledge", driverHandler.AcknowledgeTask)
		r.Post("/api/v1/driver/me/tasks/{taskId}/responses", driverHandler.SubmitTaskResponse)
		r.Post("/api/v1/driver/me/devices", driverHandler.RegisterDevice)
		r.Delete("/api/v1/driver/me/devices/{deviceId}", driverHandler.RevokeDevice)
	}

	fleetGuard := fleetrbac.NewGuard(cfg, proxy)
	r.Get("/api/v1/drivers", carrierCompany.RequireCarrierRead(companycontext.SelectCarrierCompany, proxy))
	r.Get("/api/v1/drivers/{id}", fleetGuard.WithPolicy(fleetrbac.PolicyView))
	r.Post("/api/v1/drivers", fleetGuard.WithPolicy(fleetrbac.PolicyCreate))
	r.Get("/api/v1/vehicles", carrierCompany.RequireCarrierRead(companycontext.SelectCarrierCompany, proxy))
	r.Get("/api/v1/vehicles/{id}", fleetGuard.WithPolicy(fleetrbac.PolicyView))
	r.Post("/api/v1/vehicles", fleetGuard.WithPolicy(fleetrbac.PolicyCreate))
	r.Post("/api/v1/shipments/{id}/assign-driver", fleetGuard.WithPolicy(fleetrbac.PolicyAssign))
	r.Post("/api/v1/shipments/{id}/assign-vehicle", fleetGuard.WithPolicy(fleetrbac.PolicyAssign))

	shipmentGuard := shipmentrbac.NewGuard(cfg, proxy)
	r.Post("/api/v1/shipments/from-transport-order", shipmentGuard.WithPolicy(shipmentrbac.PolicyCreate))
	r.Post("/api/v1/shipments/from-bid", shipmentGuard.WithPolicy(shipmentrbac.PolicyCreate))
	r.Post("/api/v1/shipments/{id}/accept", shipmentGuard.WithPolicy(shipmentrbac.PolicyAccept))
	r.Patch("/api/v1/shipments/{id}/status", shipmentGuard.WithPolicy(shipmentrbac.PolicyUpdateStatus))
	r.Post("/api/v1/shipments/{id}/cancel", shipmentGuard.WithPolicy(shipmentrbac.PolicyCancel))
	r.Get("/api/v1/shipper/shipments", carrierCompany.RequireShipperRead(proxy))
	r.Get("/api/v1/shipper/shipments/{id}", carrierCompany.RequireShipperRead(proxy))
	shipperDocuments := document.NewShipperHandler(cfg)
	r.Get("/api/v1/shipper/documents", carrierCompany.RequireShipperRead(http.HandlerFunc(shipperDocuments.List)))
	r.Get("/api/v1/shipper/documents/{documentId}", carrierCompany.RequireShipperRead(http.HandlerFunc(shipperDocuments.Get)))
	r.Get("/api/v1/shipper/documents/{documentId}/attachments", carrierCompany.RequireShipperRead(http.HandlerFunc(shipperDocuments.ListAttachments)))
	r.Get("/api/v1/shipper/documents/{documentId}/attachments/{attachmentId}", carrierCompany.RequireShipperRead(http.HandlerFunc(shipperDocuments.GetAttachment)))
	r.Get("/api/v1/shipper/documents/{documentId}/attachments/{attachmentId}/content", carrierCompany.RequireShipperRead(http.HandlerFunc(shipperDocuments.GetAttachmentContent)))
	carrierDocuments := document.NewCarrierHandler(shipperDocuments)
	r.Get("/api/v1/carrier/documents", carrierCompany.RequireCarrierRead(companycontext.SelectCarrierCompany, http.HandlerFunc(carrierDocuments.List)))
	r.Get("/api/v1/carrier/documents/{documentId}", carrierCompany.RequireCarrierRead(companycontext.SelectCarrierCompany, http.HandlerFunc(carrierDocuments.Get)))
	r.Get("/api/v1/carrier/documents/{documentId}/attachments", carrierCompany.RequireCarrierRead(companycontext.SelectCarrierCompany, http.HandlerFunc(carrierDocuments.ListAttachments)))
	r.Get("/api/v1/carrier/documents/{documentId}/attachments/{attachmentId}", carrierCompany.RequireCarrierRead(companycontext.SelectCarrierCompany, http.HandlerFunc(carrierDocuments.GetAttachment)))
	r.Get("/api/v1/carrier/documents/{documentId}/attachments/{attachmentId}/content", carrierCompany.RequireCarrierRead(companycontext.SelectCarrierCompany, http.HandlerFunc(carrierDocuments.GetAttachmentContent)))
	r.Post("/api/v1/documents/{id}/signing-recovery", document.RejectSigningRecovery)
	documentProxy := http.Handler(carrierCompany.RequireOperatorShipmentRead(proxy))
	if waIssuer, err := newDocumentWriteAuthorityIssuer(cfg); err == nil && waIssuer != nil {
		documentProxy = waIssuer.Wrap(documentProxy)
	} else if err != nil {
		log.Error("write authority issuer disabled due to configuration error", "error", err)
		if cfg.WriteAuthorityEnabled {
			// Fail closed for document writes when issuer cannot start while enabled.
			documentProxy = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
					carrierCompany.RequireOperatorShipmentRead(proxy)(w, r)
					return
				}
				respond.Error(w, apperrors.AuthDependencyUnavailable("write authority is not configured"))
			})
		}
	}
	r.Handle("/api/v1/documents", documentProxy)
	r.Handle("/api/v1/documents/*", documentProxy)
	r.Handle("/api/v1/signing-sessions", carrierCompany.RequireOperatorShipmentRead(proxy))
	r.Handle("/api/v1/signing-sessions/*", carrierCompany.RequireOperatorShipmentRead(proxy))
	r.Get("/api/v1/shipments", carrierCompany.RequireOperatorShipmentRead(proxy))
	r.Get("/api/v1/shipments/{id}", carrierCompany.RequireOperatorShipmentRead(proxy))

	executionGuard := executionrbac.NewGuard(cfg, proxy)
	r.Post("/api/v1/order-execution/transport-orders/{id}/execute", executionGuard.WithPolicy(executionrbac.PolicyExecute))
	r.Get("/api/v1/order-execution/transport-orders/{id}", carrierCompany.RequireCarrierRead(companycontext.SelectExecutionCompany, proxy))
	r.Post("/api/v1/order-execution/transport-orders/{id}/start", executionGuard.WithPolicy(executionrbac.PolicyStart))
	r.Get("/api/v1/order-execution/buyer/transport-orders", executionGuard.WithPolicy(executionrbac.PolicyRead))
	r.Get("/api/v1/order-execution/carrier/transport-orders", carrierCompany.RequireCarrierRead(companycontext.SelectCarrierCompany, proxy))
	r.Get("/api/v1/carrier/transport-orders", carrierCompany.RequireCarrierRead(companycontext.SelectCarrierCompany, proxy))

	rfxGuard := rfxrbac.NewGuard(cfg, proxy)
	r.Post("/api/v1/rfx-events", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/from-template", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Get("/api/v1/rfx-events", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerRead))
	r.Get("/api/v1/rfx-events/{id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerRead))
	r.Get("/api/v1/carrier/rfx-events/{id}", rfxGuard.WithPolicy(rfxrbac.PolicyCarrierRead))
	r.Patch("/api/v1/rfx-events/{id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/publish", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/cancel", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/transitions/{command}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/send-invitations", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/open-questions", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/open-responses", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/close-responses", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/start-evaluation", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/shortlist", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/award", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/archive", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/extend-deadline", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/lots", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Get("/api/v1/rfx-events/{id}/lots", rfxGuard.WithPolicy(rfxrbac.PolicyCombinedRead))
	r.Post("/api/v1/rfx-lots/{lot_id}/lanes", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/participants", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Get("/api/v1/rfx-events/{id}/participants", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerRead))
	r.Post("/api/v1/rfx-events/{id}/responses", rfxGuard.WithPolicy(rfxrbac.PolicyCarrierRespond))
	r.Get("/api/v1/rfx-events/{id}/responses", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerRead))
	r.Post("/api/v1/rfx-events/{id}/evaluation/recalculate", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/award-response", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Get("/api/v1/rfx-events/{id}/audit-events", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerRead))
	r.Get("/api/v1/rfx-events/{id}/own-award", rfxGuard.WithPolicy(rfxrbac.PolicyCarrierRead))
	r.Post("/api/v1/rfx-events/{id}/transport-orders", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Get("/api/v1/rfx-events/{id}/transport-orders", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerRead))
	r.Get("/api/v1/rfx-events/{id}/own-response", rfxGuard.WithPolicy(rfxrbac.PolicyCarrierRead))

	// RFx v3.0B questionnaire studio
	r.Get("/api/v1/rfx-events/{id}/studio", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerRead))
	r.Get("/api/v1/rfx-events/{id}/questionnaire", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerRead))
	r.Post("/api/v1/rfx-events/{id}/save-draft", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/validate-publish", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/sections", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Patch("/api/v1/rfx-events/{id}/sections/{section_id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Delete("/api/v1/rfx-events/{id}/sections/{section_id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/sections/reorder", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/questions", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Patch("/api/v1/rfx-events/{id}/questions/{question_id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Delete("/api/v1/rfx-events/{id}/questions/{question_id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/questions/{question_id}/duplicate", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/questions/reorder", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/questions/{question_id}/options", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Patch("/api/v1/rfx-events/{id}/questions/{question_id}/options/{option_id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Delete("/api/v1/rfx-events/{id}/questions/{question_id}/options/{option_id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/rules", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Patch("/api/v1/rfx-events/{id}/rules/{rule_id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Delete("/api/v1/rfx-events/{id}/rules/{rule_id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/questionnaire/publish", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/change-impact/preview", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/versions/fork-draft", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/versions/compare", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerRead))
	r.Post("/api/v1/rfx-events/{id}/versions/{version_id}/restore-draft", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Get("/api/v1/rfx-events/{id}/versions", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerRead))
	r.Get("/api/v1/rfx-events/{id}/versions/{version_id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerRead))

	// RFx v3.0E template library
	r.Get("/api/v1/rfx-templates", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerRead))
	r.Post("/api/v1/rfx-templates", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Get("/api/v1/rfx-templates/{id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerRead))
	r.Patch("/api/v1/rfx-templates/{id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Delete("/api/v1/rfx-templates/{id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-templates/{id}/archive", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-templates/{id}/versions/publish", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-templates/{id}/versions/fork-draft", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Get("/api/v1/rfx-templates/{id}/questionnaire", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerRead))
	r.Get("/api/v1/rfx-templates/{id}/versions/{version_id}/questionnaire", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerRead))
	r.Post("/api/v1/rfx-templates/{id}/sections", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Patch("/api/v1/rfx-templates/{id}/sections/{section_id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Delete("/api/v1/rfx-templates/{id}/sections/{section_id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-templates/{id}/sections/reorder", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-templates/{id}/questions", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Patch("/api/v1/rfx-templates/{id}/questions/{question_id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Delete("/api/v1/rfx-templates/{id}/questions/{question_id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-templates/{id}/questions/{question_id}/duplicate", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-templates/{id}/questions/reorder", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-templates/{id}/questions/{question_id}/options", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Patch("/api/v1/rfx-templates/{id}/questions/{question_id}/options/{option_id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Delete("/api/v1/rfx-templates/{id}/questions/{question_id}/options/{option_id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-templates/{id}/rules", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Patch("/api/v1/rfx-templates/{id}/rules/{rule_id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Delete("/api/v1/rfx-templates/{id}/rules/{rule_id}", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))

	// RFx v3.0C carrier questionnaire response
	r.Get("/api/v1/rfx-events/{id}/carrier-response", rfxGuard.WithPolicy(rfxrbac.PolicyCarrierRead))
	r.Post("/api/v1/rfx-events/{id}/carrier-response/start", rfxGuard.WithPolicy(rfxrbac.PolicyCarrierRespond))
	r.Patch("/api/v1/rfx-events/{id}/carrier-response/answers", rfxGuard.WithPolicy(rfxrbac.PolicyCarrierRespond))
	r.Post("/api/v1/rfx-events/{id}/carrier-response/validate", rfxGuard.WithPolicy(rfxrbac.PolicyCarrierRespond))
	r.Post("/api/v1/rfx-events/{id}/carrier-response/submit", rfxGuard.WithPolicy(rfxrbac.PolicyCarrierRespond))
	r.Get("/api/v1/rfx-events/{id}/carrier-response/summary", rfxGuard.WithPolicy(rfxrbac.PolicyCarrierRead))

	// RFx v3.0E7 late submission
	r.Post("/api/v1/rfx-events/{id}/late-submission-requests", rfxGuard.WithPolicy(rfxrbac.PolicyCarrierRespond))
	r.Get("/api/v1/rfx-events/{id}/late-submission-requests/mine", rfxGuard.WithPolicy(rfxrbac.PolicyCarrierRead))
	r.Get("/api/v1/rfx-events/{id}/late-submission-requests", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerRead))
	r.Post("/api/v1/rfx-events/{id}/late-submission-requests/{request_id}/approve", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/late-submission-requests/{request_id}/reject", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))

	// RFx v3.0E7 Phase 2 buyer XLSX export
	r.Group(func(r chi.Router) {
		r.Use(excelExchangeFlagMiddleware(cfg.RfxExcelExchangeEnabled))
		r.Get("/api/v1/rfx-events/{id}/xlsx-export", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
		r.Get("/api/v1/rfx-events/{id}/carrier-responses/{response_id}/xlsx-export", rfxGuard.WithPolicy(rfxrbac.PolicyCarrierRead))
		r.Post("/api/v1/rfx-events/{id}/carrier-responses/{response_id}/xlsx-import/preview", rfxGuard.WithPolicy(rfxrbac.PolicyCarrierRespond))
		r.Post("/api/v1/rfx-events/{id}/carrier-responses/{response_id}/xlsx-import/commit", rfxGuard.WithPolicy(rfxrbac.PolicyCarrierRespond))
		r.Post("/api/v1/rfx-events/{id}/xlsx-import/preview", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
		r.Post("/api/v1/rfx-events/{id}/xlsx-import/commit", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
		r.Get("/api/v1/rfx-events/xlsx-create/template", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
		r.Post("/api/v1/rfx-events/xlsx-create/preview", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
		r.Post("/api/v1/rfx-events/xlsx-create/commit", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	})

	// RFx v3.0D scoring
	r.Get("/api/v1/rfx-events/{id}/score-model", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerRead))
	r.Put("/api/v1/rfx-events/{id}/score-model", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-events/{id}/score-model/validate", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerRead))
	r.Post("/api/v1/rfx-events/{id}/score-model/publish", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Get("/api/v1/rfx-events/{id}/responses/{response_id}/score", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerRead))
	r.Get("/api/v1/rfx-events/{id}/responses/{response_id}/score/explanation", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerRead))

	r.Get("/api/v1/rfx-responses/{response_id}", rfxGuard.WithPolicy(rfxrbac.PolicyCombinedRead))
	r.Patch("/api/v1/rfx-responses/{response_id}", rfxGuard.WithPolicy(rfxrbac.PolicyCarrierRespond))
	r.Patch("/api/v1/rfx-responses/{response_id}/evaluation", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-responses/{response_id}/shortlist", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Delete("/api/v1/rfx-responses/{response_id}/shortlist", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/rfx-responses/{response_id}/submit", rfxGuard.WithPolicy(rfxrbac.PolicyCarrierRespond))
	r.Post("/api/v1/freight-requests/from-transport-order", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Get("/api/v1/freight-requests", rfxGuard.WithPolicy(rfxrbac.PolicyCombinedRead))
	r.Get("/api/v1/freight-requests/{id}", rfxGuard.WithPolicy(rfxrbac.PolicyCombinedRead))
	r.Post("/api/v1/freight-requests/{id}/publish", rfxGuard.WithPolicy(rfxrbac.PolicyBuyerManage))
	r.Post("/api/v1/freight-requests/{id}/bids", rfxGuard.WithPolicy(rfxrbac.PolicyCarrierRespond))
	r.Get("/api/v1/freight-requests/{id}/bids", rfxGuard.WithPolicy(rfxrbac.PolicyCombinedRead))
	r.Get("/api/v1/bids/{id}", rfxGuard.WithPolicy(rfxrbac.PolicyCombinedRead))
	r.Post("/api/v1/bids/{id}/submit", rfxGuard.WithPolicy(rfxrbac.PolicyCarrierRespond))
	r.Post("/api/v1/bids/{id}/accept", rfxGuard.WithPolicy(rfxrbac.PolicyAcceptBid))

	settlementGuard := settlementrbac.NewGuard(cfg, proxy)
	r.Post("/api/v1/freight-settlements", settlementGuard.WithPolicy(settlementrbac.PolicyMutate))
	r.Get("/api/v1/freight-settlements", settlementGuard.WithPolicy(settlementrbac.PolicyRead))
	r.Get("/api/v1/freight-settlements/{id}", settlementGuard.WithPolicy(settlementrbac.PolicyRead))
	r.Post("/api/v1/freight-settlements/{id}/accessorials", settlementGuard.WithPolicy(settlementrbac.PolicyMutate))
	r.Post("/api/v1/freight-settlements/{id}/accessorials/{accessorialId}/approve", settlementGuard.WithPolicy(settlementrbac.PolicyMutate))
	r.Post("/api/v1/freight-settlements/{id}/accessorials/{accessorialId}/reject", settlementGuard.WithPolicy(settlementrbac.PolicyMutate))
	r.Post("/api/v1/freight-settlements/{id}/disputes", settlementGuard.WithPolicy(settlementrbac.PolicyMutate))
	r.Post("/api/v1/freight-settlements/{id}/disputes/{disputeId}/resolve", settlementGuard.WithPolicy(settlementrbac.PolicyMutate))
	r.Post("/api/v1/freight-settlements/{id}/submit-for-review", settlementGuard.WithPolicy(settlementrbac.PolicyMutate))
	r.Post("/api/v1/freight-settlements/{id}/approve", settlementGuard.WithPolicy(settlementrbac.PolicyMutate))
	r.Post("/api/v1/freight-settlements/{id}/mark-documents-ready", settlementGuard.WithPolicy(settlementrbac.PolicyMutate))
	r.Post("/api/v1/freight-settlements/{id}/mark-ready-for-payment", settlementGuard.WithPolicy(settlementrbac.PolicyMutate))
	r.Post("/api/v1/freight-settlements/{id}/include-in-register", settlementGuard.WithPolicy(settlementrbac.PolicyMutate))

	billingGuard := billingrbac.NewGuard(cfg, proxy)
	r.Post("/api/v1/billing-registers", billingGuard.WithPolicy(billingrbac.PolicyMutate))
	r.Get("/api/v1/billing-registers", billingGuard.WithPolicy(billingrbac.PolicyRead))
	r.Get("/api/v1/billing-registers/{id}", billingGuard.WithPolicy(billingrbac.PolicyRead))
	r.Post("/api/v1/billing-registers/{id}/settlements", billingGuard.WithPolicy(billingrbac.PolicyMutate))
	r.Delete("/api/v1/billing-registers/{id}/settlements/{settlementId}", billingGuard.WithPolicy(billingrbac.PolicyMutate))
	r.Post("/api/v1/billing-registers/{id}/calculate", billingGuard.WithPolicy(billingrbac.PolicyMutate))
	r.Post("/api/v1/billing-registers/{id}/approve", billingGuard.WithPolicy(billingrbac.PolicyMutate))
	r.Post("/api/v1/billing-registers/{id}/closing-document-package", billingGuard.WithPolicy(billingrbac.PolicyMutate))
	r.Get("/api/v1/billing-registers/{id}/items", billingGuard.WithPolicy(billingrbac.PolicyRead))
	r.Post("/api/v1/billing-registers/{id}/mark-sent-to-edo", billingGuard.WithPolicy(billingrbac.PolicyMutate))
	r.Post("/api/v1/billing-registers/{id}/mark-signed", billingGuard.WithPolicy(billingrbac.PolicyMutate))
	r.Post("/api/v1/billing-registers/{id}/mark-paid", billingGuard.WithPolicy(billingrbac.PolicyMutate))
	r.Post("/api/v1/billing-registers/{id}/close", billingGuard.WithPolicy(billingrbac.PolicyMutate))

	paymentGuard := paymentrbac.NewGuard(cfg, proxy)
	r.Get("/api/v1/payment-obligations", paymentGuard.WithPolicy(paymentrbac.PolicyRead))
	r.Get("/api/v1/payment-obligations/{id}", paymentGuard.WithPolicy(paymentrbac.PolicyRead))
	r.Patch("/api/v1/payment-obligations/{id}/due-date", paymentGuard.WithPolicy(paymentrbac.PolicyCreate))
	r.Post("/api/v1/payments", paymentGuard.WithPolicy(paymentrbac.PolicyCreate))
	r.Get("/api/v1/payments", paymentGuard.WithPolicy(paymentrbac.PolicyRead))
	r.Get("/api/v1/payments/{id}", paymentGuard.WithPolicy(paymentrbac.PolicyRead))
	r.Get("/api/v1/payments/{id}/allocations", paymentGuard.WithPolicy(paymentrbac.PolicyRead))
	r.Get("/api/v1/payments/{id}/audit-events", paymentGuard.WithPolicy(paymentrbac.PolicyRead))
	r.Get("/api/v1/payments/{id}/eligible-obligations", paymentGuard.WithPolicy(paymentrbac.PolicyRead))
	r.Post("/api/v1/payments/{id}/allocations", paymentGuard.WithPolicy(paymentrbac.PolicyAllocate))
	r.Post("/api/v1/payments/{id}/reconcile", paymentGuard.WithPolicy(paymentrbac.PolicyReconcile))
	r.Post("/api/v1/payment-allocations/{id}/void", paymentGuard.WithPolicy(paymentrbac.PolicyVoid))
	r.Post("/api/v1/payments/{id}/void", paymentGuard.WithPolicy(paymentrbac.PolicyVoid))

	contractRateHandler := contractrates.NewHandler(log, cfg)
	ratesGuard := ratesrbac.NewGuard(cfg, contractRateHandler)

	r.Get("/api/v1/transport-contracts", ratesGuard.WithPolicy(ratesrbac.PolicyRead))
	r.Post("/api/v1/transport-contracts", ratesGuard.WithPolicy(ratesrbac.PolicyCreateContract))
	r.Get("/api/v1/transport-contracts/{id}", ratesGuard.WithPolicy(ratesrbac.PolicyRead))
	r.Patch("/api/v1/transport-contracts/{id}", ratesGuard.WithPolicy(ratesrbac.PolicyEditContract))
	r.Post("/api/v1/transport-contracts/{id}/activate", ratesGuard.WithPolicy(ratesrbac.PolicyContractLifecycle))
	r.Post("/api/v1/transport-contracts/{id}/suspend", ratesGuard.WithPolicy(ratesrbac.PolicyContractLifecycle))
	r.Post("/api/v1/transport-contracts/{id}/reactivate", ratesGuard.WithPolicy(ratesrbac.PolicyContractLifecycle))
	r.Post("/api/v1/transport-contracts/{id}/terminate", ratesGuard.WithPolicy(ratesrbac.PolicyContractLifecycle))
	r.Post("/api/v1/transport-contracts/{id}/cancel", ratesGuard.WithPolicy(ratesrbac.PolicyContractLifecycle))
	r.Get("/api/v1/transport-contracts/{contractId}/rate-cards", ratesGuard.WithPolicy(ratesrbac.PolicyRead))
	r.Post("/api/v1/transport-contracts/{contractId}/rate-cards", ratesGuard.WithPolicy(ratesrbac.PolicyCreateRateCard))
	r.Get("/api/v1/rate-cards/{id}", ratesGuard.WithPolicy(ratesrbac.PolicyRead))
	r.Get("/api/v1/rate-cards/{id}/versions", ratesGuard.WithPolicy(ratesrbac.PolicyRead))
	r.Post("/api/v1/rate-cards/{id}/versions", ratesGuard.WithPolicy(ratesrbac.PolicyEditDraftRateVersion))
	r.Get("/api/v1/rate-card-versions/{id}", ratesGuard.WithPolicy(ratesrbac.PolicyRead))
	r.Patch("/api/v1/rate-card-versions/{id}", ratesGuard.WithPolicy(ratesrbac.PolicyEditDraftRateVersion))
	r.Delete("/api/v1/rate-card-versions/{id}", ratesGuard.WithPolicy(ratesrbac.PolicyEditDraftRateVersion))
	r.Post("/api/v1/rate-card-versions/{id}/activate", ratesGuard.WithPolicy(ratesrbac.PolicyActivateRateVersion))
	r.Get("/api/v1/rate-card-versions/{id}/rate-lines", ratesGuard.WithPolicy(ratesrbac.PolicyRead))
	r.Post("/api/v1/rate-card-versions/{id}/rate-lines", ratesGuard.WithPolicy(ratesrbac.PolicyEditDraftRate))
	r.Get("/api/v1/rate-lines/{id}", ratesGuard.WithPolicy(ratesrbac.PolicyRead))
	r.Patch("/api/v1/rate-lines/{id}", ratesGuard.WithPolicy(ratesrbac.PolicyEditDraftRate))
	r.Delete("/api/v1/rate-lines/{id}", ratesGuard.WithPolicy(ratesrbac.PolicyEditDraftRate))
	r.Get("/api/v1/rate-lines/{id}/components", ratesGuard.WithPolicy(ratesrbac.PolicyRead))
	r.Post("/api/v1/rate-lines/{id}/components", ratesGuard.WithPolicy(ratesrbac.PolicyEditDraftRate))
	r.Patch("/api/v1/rate-components/{id}", ratesGuard.WithPolicy(ratesrbac.PolicyEditDraftRate))
	r.Delete("/api/v1/rate-components/{id}", ratesGuard.WithPolicy(ratesrbac.PolicyEditDraftRate))
	r.Post("/api/v1/rates/resolve", ratesGuard.WithPolicy(ratesrbac.PolicySimulate))

	transportOrderGuard := transportorderrbac.NewGuard(cfg, proxy)
	r.Post("/api/v1/transport-orders", transportOrderGuard.WithPolicy(transportorderrbac.PolicyCreate))
	r.Get("/api/v1/transport-orders", transportOrderGuard.WithPolicy(transportorderrbac.PolicyList))
	r.Get("/api/v1/transport-orders/{id}", transportOrderGuard.WithPolicy(transportorderrbac.PolicyRead))
	r.Patch("/api/v1/transport-orders/{id}", transportOrderGuard.WithPolicy(transportorderrbac.PolicyMutate))
	r.Post("/api/v1/transport-orders/{id}/submit", transportOrderGuard.WithPolicy(transportorderrbac.PolicyMutate))
	r.Post("/api/v1/transport-orders/{id}/cancel", transportOrderGuard.WithPolicy(transportorderrbac.PolicyMutate))
	r.Get("/api/v1/locations", transportOrderGuard.WithPolicy(transportorderrbac.PolicyList))
	r.Get("/api/v1/locations/{id}", transportOrderGuard.WithPolicy(transportorderrbac.PolicyRead))
	r.Get("/api/v1/cargoes/{id}", transportOrderGuard.WithPolicy(transportorderrbac.PolicyRead))

	freightCostHandler := freightcost.NewHandler(log, cfg)
	freightCostGuard := freightcostrbac.NewGuard(cfg, freightCostHandler)
	r.Get("/api/v1/freight-costs", freightCostGuard.WithPolicy(freightcostrbac.PolicyRead))
	r.Get("/api/v1/freight-costs/summary", freightCostGuard.WithPolicy(freightcostrbac.PolicyRead))
	r.Get("/api/v1/freight-costs/transport-orders/{transportOrderId}", freightCostGuard.WithPolicy(freightcostrbac.PolicyRead))
	r.Get("/api/v1/freight-costs/transport-orders/{transportOrderId}/variance-detail", freightCostGuard.WithPolicy(freightcostrbac.PolicyBuyerAnalytics))
	r.Get("/api/v1/freight-costs/accessorials/summary", freightCostGuard.WithPolicy(freightcostrbac.PolicyBuyerAnalytics))
	r.Get("/api/v1/freight-costs/carriers/performance", freightCostGuard.WithPolicy(freightcostrbac.PolicyRead))
	r.Get("/api/v1/freight-costs/lanes/performance", freightCostGuard.WithPolicy(freightcostrbac.PolicyRead))
	r.Get("/api/v1/freight-costs/analytics/overview", freightCostGuard.WithPolicy(freightcostrbac.PolicyBuyerAnalytics))
	r.Get("/api/v1/freight-costs/analytics/lanes", freightCostGuard.WithPolicy(freightcostrbac.PolicyBuyerAnalytics))
	r.Get("/api/v1/freight-costs/analytics/carriers", freightCostGuard.WithPolicy(freightcostrbac.PolicyBuyerAnalytics))
	r.Get("/api/v1/freight-costs/analytics/accessorials", freightCostGuard.WithPolicy(freightcostrbac.PolicyBuyerAnalytics))
	r.Get("/api/v1/freight-costs/opportunities", freightCostGuard.WithPolicy(freightcostrbac.PolicyBuyerAnalytics))

	companyGuard := companyrbac.NewGuard(cfg, proxy)
	r.Post("/api/v1/companies", companyGuard.WithPolicy(companyrbac.PolicyCreate))
	r.Get("/api/v1/companies", companyGuard.WithPolicy(companyrbac.PolicyList))
	r.Get("/api/v1/companies/{id}", companyGuard.WithPolicy(companyrbac.PolicyRead))
	r.Patch("/api/v1/companies/{id}", companyGuard.WithPolicy(companyrbac.PolicyUpdate))
	r.Delete("/api/v1/companies/{id}", companyGuard.WithPolicy(companyrbac.PolicyDelete))
	r.Get("/api/v1/companies/{company_id}/members", companyGuard.WithPolicy(companyrbac.PolicyReadMembers))
	r.Post("/api/v1/companies/{company_id}/members", companyGuard.WithPolicy(companyrbac.PolicyManageMembers))
	r.Patch("/api/v1/companies/{company_id}/members/{membership_id}", companyGuard.WithPolicy(companyrbac.PolicyManageMembers))
	r.Delete("/api/v1/companies/{company_id}/members/{membership_id}", companyGuard.WithPolicy(companyrbac.PolicyManageMembers))

	networkGuard := bnorbac.NewGuard(cfg, proxy)
	r.Post("/api/v1/network/load-opportunities", networkGuard.WithPolicy(bnorbac.PolicyPublishLoad))
	r.Get("/api/v1/network/load-opportunities", networkGuard.WithPolicy(bnorbac.PolicyReadOwnLoad))
	r.Get("/api/v1/network/load-opportunities/{id}", networkGuard.WithPolicy(bnorbac.PolicyReadOwnLoad))
	r.Patch("/api/v1/network/load-opportunities/{id}", networkGuard.WithPolicy(bnorbac.PolicyPublishLoad))
	r.Post("/api/v1/network/load-opportunities/{id}/publish", networkGuard.WithPolicy(bnorbac.PolicyPublishLoad))
	r.Post("/api/v1/network/load-opportunities/{id}/withdraw", networkGuard.WithPolicy(bnorbac.PolicyWithdrawLoad))
	r.Post("/api/v1/network/capacities", networkGuard.WithPolicy(bnorbac.PolicyPublishCapacity))
	r.Get("/api/v1/network/capacities", networkGuard.WithPolicy(bnorbac.PolicyReadOwnCapacity))
	r.Get("/api/v1/network/capacities/{id}", networkGuard.WithPolicy(bnorbac.PolicyReadOwnCapacity))
	r.Patch("/api/v1/network/capacities/{id}", networkGuard.WithPolicy(bnorbac.PolicyPublishCapacity))
	r.Post("/api/v1/network/capacities/{id}/withdraw", networkGuard.WithPolicy(bnorbac.PolicyWithdrawCapacity))
	r.Post("/api/v1/network/shipments/{shipmentId}/predicted-capacity", networkGuard.WithPolicy(bnorbac.PolicyPublishCapacity))
	r.Get("/api/v1/network/predicted-capacities", networkGuard.WithPolicy(bnorbac.PolicyReadOwnCapacity))
	r.Get("/api/v1/network/predicted-capacities/{id}", networkGuard.WithPolicy(bnorbac.PolicyReadOwnCapacity))
	r.Post("/api/v1/network/predicted-capacities/{id}/refresh", networkGuard.WithPolicy(bnorbac.PolicyPublishCapacity))
	r.Post("/api/v1/network/predicted-capacities/{id}/activate", networkGuard.WithPolicy(bnorbac.PolicyPublishCapacity))
	r.Post("/api/v1/network/next-load/search", networkGuard.WithPolicy(bnorbac.PolicySearchNextLoad))
	r.Post("/api/v1/network/consolidation/search", networkGuard.WithPolicy(bnorbac.PolicySearchConsolidation))
	r.Post("/api/v1/network/chain-searches", networkGuard.WithPolicy(bnorbac.PolicySearchChain))
	r.Get("/api/v1/network/chain-searches/{searchId}", networkGuard.WithPolicy(bnorbac.PolicySearchChain))
	r.Get("/api/v1/network/chain-searches/{searchId}/candidates", networkGuard.WithPolicy(bnorbac.PolicySearchChain))
	r.Post("/api/v1/network/route-plans/evaluate", networkGuard.WithPolicy(bnorbac.PolicyEvaluateRoutePlan))
	r.Get("/api/v1/network/route-plans/{id}", networkGuard.WithPolicy(bnorbac.PolicyEvaluateRoutePlan))
	r.Post("/api/v1/network/route-plans/{id}/accept", networkGuard.WithPolicy(bnorbac.PolicyEvaluateRoutePlan))
	r.Post("/api/v1/network/route-plans/{id}/activate", networkGuard.WithPolicy(bnorbac.PolicyEvaluateRoutePlan))
	r.Get("/api/v1/network/marketplace/load-opportunities", networkGuard.WithPolicy(bnorbac.PolicyViewMarketplaceLoads))
	r.Get("/api/v1/network/marketplace/load-opportunities/{id}", networkGuard.WithPolicy(bnorbac.PolicyViewMarketplaceLoads))
	r.Get("/api/v1/network/marketplace/capacities", networkGuard.WithPolicy(bnorbac.PolicyViewMarketplaceCapacities))
	r.Get("/api/v1/network/marketplace/capacities/{id}", networkGuard.WithPolicy(bnorbac.PolicyViewMarketplaceCapacities))
	r.Get("/api/v1/network/compatibility/cargo-types", networkGuard.WithPolicy(bnorbac.PolicyReadCompatibility))
	r.Get("/api/v1/network/compatibility/equipment-types", networkGuard.WithPolicy(bnorbac.PolicyReadCompatibility))
	r.Get("/api/v1/network/compatibility/pallet-types", networkGuard.WithPolicy(bnorbac.PolicyReadCompatibility))
	r.Get("/api/v1/network/compatibility/packaging-types", networkGuard.WithPolicy(bnorbac.PolicyReadCompatibility))
	r.Get("/api/v1/network/compatibility/rule-sets", networkGuard.WithPolicy(bnorbac.PolicyReadCompatibility))
	r.Post("/api/v1/network/compatibility/rule-sets", networkGuard.WithPolicy(bnorbac.PolicyManageCompatibilityRules))
	r.Post("/api/v1/network/compatibility/rule-sets/{id}/rules", networkGuard.WithPolicy(bnorbac.PolicyManageCompatibilityRules))
	r.Delete("/api/v1/network/compatibility/rule-sets/{id}/rules/{ruleCode}", networkGuard.WithPolicy(bnorbac.PolicyManageCompatibilityRules))
	r.Post("/api/v1/network/compatibility/rule-sets/{id}/activate", networkGuard.WithPolicy(bnorbac.PolicyManageCompatibilityRules))
	r.Post("/api/v1/network/compatibility/rule-sets/{id}/retire", networkGuard.WithPolicy(bnorbac.PolicyManageCompatibilityRules))
	r.Post("/api/v1/network/compatibility/cargo-equipment/evaluate", networkGuard.WithPolicy(bnorbac.PolicyReadCompatibility))
	r.Post("/api/v1/network/compatibility/groupage/evaluate", networkGuard.WithPolicy(bnorbac.PolicyReadCompatibility))

	analyticsHandler := analytics.NewHandler(log, cfg)
	r.Get("/api/v1/analytics/kpis/{kpiId}", analyticsHandler.Get)

	r.Handle("/api/*", proxy)
	r.Handle("/api", proxy)

	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		respond.Error(w, apperrors.RouteNotFound("no route found for path"))
	})

	return r
}

func newDocumentWriteAuthorityIssuer(cfg config.Config) (*writeauthorityissuer.IssuerMiddleware, error) {
	if !cfg.WriteAuthorityEnabled {
		return nil, nil
	}
	waCfg := writeauthorityissuer.Config{
		Enabled:       true,
		GatewayKID:    cfg.WriteAuthorityGatewayKID,
		PrivateKeyPEM: cfg.WriteAuthorityGatewayKeyPEM,
	}
	reg, err := waCfg.BuildRegistry()
	if err != nil {
		return nil, err
	}
	httpClient := &http.Client{Timeout: time.Duration(cfg.ProxyTimeoutSeconds) * time.Second}
	identity := companycontext.NewIdentityClient(httpClient, cfg.Services.Identity)
	shipmentAuthority := writeauthorityissuer.NewShipmentAuthorityClient(httpClient, cfg.Services.Shipment, cfg.InternalServiceToken)
	documentAuthority := writeauthorityissuer.NewDocumentAuthorityClient(httpClient, cfg.Services.Document, cfg.DocumentOwnershipGatewayToken)
	return writeauthorityissuer.NewIssuerMiddleware(
		true,
		reg,
		identity,
		shipmentAuthority,
		writeauthorityissuer.NewIdentityPermissionAuthority(identity),
		documentAuthority,
	)
}

func excelExchangeFlagMiddleware(enabled bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !enabled {
				http.NotFound(w, r)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
