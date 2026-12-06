package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/freight-platform/document-service/internal/config"
	httpserver "github.com/freight-platform/document-service/internal/http"
	"github.com/freight-platform/document-service/internal/platform/database"
	"github.com/freight-platform/document-service/internal/platform/logger"
	"github.com/freight-platform/document-service/internal/platform/storage"
	"github.com/freight-platform/document-service/internal/repository"
	"github.com/freight-platform/document-service/internal/service"
	"github.com/freight-platform/document-service/internal/writegrant"
	"github.com/freight-platform/shared-go/internalauth"
	"github.com/freight-platform/shared-go/metrics"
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

	docRepo := repository.NewDocumentRepository(db.Pool)
	signingRepo := repository.NewSigningRepository(db.Pool)

	docSvc := service.NewDocumentService(docRepo)
	signingSvc := service.NewSigningService(signingRepo, docRepo)
	objectCfg, err := storage.LoadConfig(cfg.StorageRoot)
	if err != nil {
		log.Error("failed to init object storage", slog.String("error", "object storage configuration is invalid"))
		os.Exit(1)
	}
	store, err := storage.Open(objectCfg)
	if err != nil {
		log.Error("failed to init object storage", slog.String("error", "object storage configuration is invalid"))
		os.Exit(1)
	}
	attachmentRepo := repository.NewAttachmentRepository(db.Pool)
	docSvc.UseObjectStore(store)
	docSvc.UseAttachmentLookup(attachmentRepo)
	attachmentSvc := service.NewAttachmentService(docRepo, store, attachmentRepo)
	shipperSvc := service.NewShipperDocumentService(docRepo, attachmentSvc)
	carrierSvc := service.NewCarrierDocumentService(docRepo, attachmentSvc)
	podSvc := service.NewPODUploadService(db.Pool, docSvc, store, 10<<20)
	actionSvc := service.NewPODActionEvidenceService(repository.NewPODActionEvidenceRepository(db.Pool), store, 10<<20, service.ActionObjectPlacementFromConfig(objectCfg))

	authority, err := writegrant.Load(db.Pool)
	if err != nil {
		log.Error("write authority verifier is not available", slog.String("error", err.Error()))
		os.Exit(1)
	}
	if authority != nil {
		docSvc.RequireVerifiedWrites()
		attachmentSvc.RequireVerifiedWrites()
		actionSvc.RequireVerifiedWrites()
	}
	router := httpserver.NewRouter(log, db.Pool, docSvc, signingSvc, podSvc, attachmentSvc, shipperSvc, carrierSvc, actionSvc, internalauth.Config{
		Token:       cfg.PODActionEvidenceShipmentServiceToken,
		Environment: cfg.Environment,
	}, authority)

	server := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.HTTPPort),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Info("starting http server", slog.Int("port", cfg.HTTPPort))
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

	log.Info("shutdown complete")
}
