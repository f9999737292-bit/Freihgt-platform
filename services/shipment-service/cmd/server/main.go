package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/freight-platform/shared-go/metrics"
	"github.com/freight-platform/shared-go/writeauthority"
	"github.com/freight-platform/shipment-service/internal/config"
	httpserver "github.com/freight-platform/shipment-service/internal/http"
	"github.com/freight-platform/shipment-service/internal/notification"
	"github.com/freight-platform/shipment-service/internal/outbox"
	"github.com/freight-platform/shipment-service/internal/platform/database"
	"github.com/freight-platform/shipment-service/internal/platform/logger"
	"github.com/freight-platform/shipment-service/internal/podauthority"
	"github.com/freight-platform/shipment-service/internal/push"
	"github.com/freight-platform/shipment-service/internal/repository"
	"github.com/freight-platform/shipment-service/internal/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", slog.String("error", err.Error()))
		os.Exit(1)
	}

	log := logger.New(cfg.ServiceName, cfg.LogLevel, cfg.Environment)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("failed to connect to database", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer db.Close()
	metrics.RegisterPgxPoolMetrics(cfg.ServiceName, db.Pool)

	shipmentRepo := repository.NewShipmentRepository(db.Pool)
	orderExecutionRepo := repository.NewOrderExecutionRepository(db.Pool)
	driverRepo := repository.NewDriverRepository(db.Pool)
	vehicleRepo := repository.NewVehicleRepository(db.Pool)

	shipmentSvc := service.NewShipmentService(shipmentRepo, driverRepo, vehicleRepo)
	shipmentSvc.BindPredictionInput(shipmentRepo)
	orderExecutionSvc := service.NewOrderExecutionService(orderExecutionRepo, shipmentSvc)
	statusHistorySvc := service.NewStatusHistoryService(shipmentRepo)
	statusSummaryRepo := repository.NewShipmentStatusSummaryRepository(db.Pool)
	statusSummarySvc := service.NewStatusSummaryService(statusSummaryRepo)
	driverSvc := service.NewDriverService(driverRepo)
	vehicleSvc := service.NewVehicleService(vehicleRepo)
	driverOpsRepo := repository.NewDriverOperationsRepository(db.Pool)
	driverOpsSvc := service.NewDriverOperationsService(driverRepo, shipmentRepo, driverOpsRepo)
	executionCommands := repository.NewTransportExecutionCommandRepository(db.Pool)
	driverOpsSvc.BindMultistopDeparture(executionCommands)
	driverOpsSvc.BindDriverExecutionContext(repository.NewTransportExecutionRepository(db.Pool))
	driverStopSvc := service.NewDriverStopService(driverRepo, executionCommands)
	evidenceSvc := service.NewExecutionEvidenceService(shipmentRepo)
	driverTaskRepo := repository.NewDriverTaskRepository(db.Pool)
	driverDeviceRepo := repository.NewDriverDeviceRepository(db.Pool)
	driverTaskSvc := service.NewDriverTaskService(driverRepo, shipmentRepo, driverTaskRepo, driverDeviceRepo)

	var pushProvider push.Provider
	if cfg.FCM.ProjectID != "" && cfg.FCM.AccessToken != "" {
		pushProvider = push.NewFCMProvider(push.FCMConfig{ProjectID: cfg.FCM.ProjectID, AccessToken: cfg.FCM.AccessToken})
		log.Info("FCM push provider configured")
	} else {
		pushProvider = push.NewFakeProvider()
		log.Info("FCM credentials absent; using fake push provider")
	}

	notificationWorker := notification.NewWorker(notification.WorkerConfig{
		Enabled:      cfg.Notification.Enabled,
		WorkerID:     cfg.Notification.WorkerID,
		PollInterval: cfg.Notification.PollInterval,
		BatchSize:    cfg.Notification.BatchSize,
		LeaseTimeout: cfg.Notification.LeaseTimeout,
		MaxAttempts:  cfg.Notification.MaxAttempts,
		RetryBackoff: cfg.Notification.RetryBackoff,
	}, driverDeviceRepo, driverTaskRepo, pushProvider, log)
	notificationWorker.Start(ctx)

	var outboxWorker *outbox.Worker
	var outboxPublisher outbox.EventPublisher
	if cfg.Outbox.Enabled {
		publisher, err := outbox.NewPublisher(cfg.Outbox)
		if err != nil {
			log.Error("failed to configure outbox publisher", slog.String("error", err.Error()))
			os.Exit(1)
		}
		outboxPublisher = publisher
		outboxWorker = outbox.NewWorker(cfg.Outbox, shipmentRepo, publisher, log, outbox.NewRealClock())
		outboxWorker.Start(ctx)
		log.Info("outbox worker started",
			slog.String("worker_id", cfg.Outbox.WorkerID),
			slog.String("transport", cfg.Outbox.Transport),
		)
	}

	executionRepo := repository.NewTransportExecutionRepository(db.Pool)
	executionRepo.SetRelationshipActivationEnabled(cfg.RelationshipActivationEnabled)
	driverStopSvc.BindDeliveryDisposition(executionRepo)
	sourceRepo := repository.NewShipmentSourceAuthorityRepository(db.Pool)
	relationshipToken := cfg.ShipmentRelationshipServiceToken
	if relationshipToken == "" || relationshipToken == cfg.InternalServiceToken {
		relationshipToken = ""
	}
	var podIssuer *writeauthority.Issuer
	if cfg.PODProtectedFlowEnabled {
		podIssuer, err = podauthority.NewIssuerFromPEM(cfg.WriteAuthoritySigningKID, cfg.WriteAuthoritySigningKeyPEM)
		if err != nil {
			log.Error("pod authority signing key is invalid")
			os.Exit(1)
		}
		executionCommands.EnablePODProtectedFlow(podauthority.CommandEvidenceAuthority{})
		shipmentRepo.EnablePODProtectedFlow(podauthority.CommandEvidenceAuthority{})
		log.Info("pod protected flow reads completed evidence on the command transaction and fails closed if that function or its execute privilege is missing")
		if podIssuer == nil {
			log.Info("pod protected flow is on without a signing key; grant mint stays fail-closed")
		}
	} else {
		log.Info("pod protected flow is off; delivery confirm keeps the legacy sequence and grant mint stays disabled")
	}
	router := httpserver.WithPODAuthority(
		httpserver.WithShipmentRelationshipCreate(
			httpserver.WithShipmentSourceAuthority(
				httpserver.NewRouter(log, db.Pool, shipmentSvc, orderExecutionSvc, statusHistorySvc, statusSummarySvc, driverSvc, vehicleSvc, driverOpsSvc, driverTaskSvc, driverStopSvc, evidenceSvc, cfg.InternalServiceToken, executionRepo, cfg.AnalyticsSourceCallerToken),
				cfg.CompanyRelationshipRevalidationToken,
				service.NewShipmentSourceAuthority(sourceRepo),
			),
			cfg.JWTSecret,
			service.NewRelationshipCreateInitiator(sourceRepo, service.NewCompanyRelationshipCreateClient(cfg.CompanyRelationshipBaseURL, relationshipToken, nil)),
		),
		cfg.InternalServiceToken,
		podauthority.NewService(podauthority.NewPostgresStore(db.Pool), podIssuer),
	)

	listenAddr, err := config.HTTPListenAddr(cfg.HTTPListenHost, cfg.HTTPPort)
	if err != nil {
		log.Error("invalid http listen address", slog.String("error", err.Error()))
		os.Exit(1)
	}
	server := &http.Server{
		Addr:              listenAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Info("starting http server", slog.Int("port", cfg.HTTPPort), slog.String("listen_host", cfg.HTTPListenHost))
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("http server error", slog.String("error", err.Error()))
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	log.Info("shutdown signal received")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error("graceful shutdown failed", slog.String("error", err.Error()))
		os.Exit(1)
	}

	if outboxWorker != nil {
		workerWaitCtx, workerCancel := context.WithTimeout(context.Background(), cfg.Outbox.PublishTimeout+cfg.Outbox.PollInterval)
		defer workerCancel()
		if err := outboxWorker.Wait(workerWaitCtx); err != nil {
			log.Warn("outbox worker shutdown timed out", slog.String("error", err.Error()))
		}
	}
	notificationWorker.Wait()

	if closer, ok := outboxPublisher.(outbox.CloseablePublisher); ok {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer closeCancel()
		if err := closer.Close(closeCtx); err != nil {
			log.Warn("outbox publisher close timed out", slog.String("error", err.Error()))
		}
	}

	log.Info("shutdown complete")
}
