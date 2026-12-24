package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	_ "radare-datarecon/apps/backend/docs"
	"radare-datarecon/apps/backend/internal/cache"
	"radare-datarecon/apps/backend/internal/config"
	"radare-datarecon/apps/backend/internal/handlers"
	"radare-datarecon/apps/backend/internal/middleware"
	"radare-datarecon/apps/backend/internal/workers"
	"radare-datarecon/database"
	"syscall"
	"time"

	httpSwagger "github.com/swaggo/http-swagger"
)

// @title Radare API
// @version 1.0
// @description API para o sistema de reconciliação de dados Radare.
// @termsOfService http://swagger.io/terms/

// @contact.name Nilton Aguiar
// @contact.url http://nilbyte.com.br
// @contact.email nilton.naab@gmail.com

// @license.name MIT
// @license.url https://opensource.org/licenses/MIT

// @host localhost:8080
// @BasePath /api

// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization

func main() {
	// Load application configuration from environment variables.
	cfg := config.Load()

	database.ConnectCoreDB(database.CoreConfig{
		Host:     cfg.DBHost,
		Port:     cfg.DBPort,
		User:     cfg.DBUser,
		Password: cfg.DBPassword,
		Name:     cfg.DBName,
		SSLMode:  cfg.DBSslMode,
		TimeZone: "UTC",
	}.DSN())

	if err := database.CoreMigrateUp(database.CoreDB); err != nil {
		slog.Error("CoreDB migration failed", "error", err)
		os.Exit(1)
	}
	if err := database.CoreSeedUp(database.CoreDB); err != nil {
		slog.Error("CoreDB seed failed", "error", err)
		os.Exit(1)
	}

	// Connect to observability LogDB (optional). Falls back to main DB if unset.
	database.ConnectLogDB(cfg.LogDBURL)

	if err := database.LogMigrateUp(database.LogDB); err != nil {
		slog.Error("LogDB migration failed", "error", err)
		os.Exit(1)
	}
	if err := database.LogSeedUp(database.LogDB); err != nil {
		slog.Error("LogDB seed failed", "error", err)
		os.Exit(1)
	}

	// Connect to Redis (optional — app continues if not configured).
	if err := cache.Connect(cfg.RedisURL); err != nil {
		slog.Warn("Redis unavailable — running without cache", "error", err)
	}
	defer cache.Disconnect()

	// Background context for long-lived workers; cancelled on shutdown signal.
	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()

	// Start MQTT ingestion worker if configured.
	if err := workers.StartMQTTWorker(workerCtx, workers.MQTTConfig{
		BrokerURL:   cfg.MQTTBrokerURL,
		ClientID:    cfg.MQTTClientID,
		TopicPrefix: cfg.MQTTTopicPrefix,
		Username:    cfg.MQTTUsername,
		Password:    cfg.MQTTPassword,
	}); err != nil {
		slog.Warn("MQTT worker failed to start", "error", err)
	}

	// Start InfluxDB ingestion worker if configured.
	if err := workers.StartInfluxWorker(workerCtx, workers.InfluxConfig{
		URL:          cfg.InfluxURL,
		Token:        cfg.InfluxToken,
		Org:          cfg.InfluxOrg,
		Bucket:       cfg.InfluxBucket,
		PollInterval: cfg.InfluxPollInterval,
	}); err != nil {
		slog.Warn("Influx worker failed to start", "error", err)
	}

	// Ensure reconciliation partitions exist (runs in background).
	workers.StartPartitionWorker(workerCtx, database.CoreDB)

	// Start partition pruning worker (drops old partitions per PARTITION_RETENTION_DAYS).
	workers.StartPartitionPruningWorker(workerCtx, database.CoreDB)

	// Start LogDB retention worker (purges old logs per LOG_RETENTION_DAYS).
	workers.StartLogDBRetentionWorker(workerCtx, database.LogDB)

	// Start background reconciliation worker.
	workers.StartReconciliationWorker(workerCtx, 5)

	// Start scheduler worker (triggers reconciliation on workspace schedule intervals).
	workers.StartSchedulerWorker(workerCtx, database.CoreDB)

	// Instantiate the authentication middleware with the JWT secret.
	authMiddleware := middleware.NewAuthMiddleware(cfg.JWTSecret)
	ingestAuth := middleware.JWTOrAPIKeyMiddleware(cfg.JWTSecret, database.CoreDB)

	opts := middleware.OptionsHandler

	// Register handlers for the API endpoints.
	// Each handler is wrapped with middleware for logging, error handling, and authentication.
	http.Handle("/api/register", opts(middleware.LoggingMiddleware(middleware.ErrorHandler(handlers.Register))))
	http.Handle("/api/login", opts(middleware.LoggingMiddleware(middleware.ErrorHandler(handlers.LoginHandler(cfg.JWTSecret)))))
	http.Handle("/api/refresh", opts(middleware.LoggingMiddleware(authMiddleware(middleware.ErrorHandler(handlers.RefreshHandler(cfg.JWTSecret))))))
	http.Handle("/api/profile", opts(middleware.LoggingMiddleware(authMiddleware(middleware.ErrorHandler(handlers.GetUserProfile)))))
	http.Handle("/api/profile/update", opts(middleware.LoggingMiddleware(authMiddleware(middleware.ErrorHandler(handlers.UpdateUserProfile)))))
	http.Handle("/api/profile/password", opts(middleware.LoggingMiddleware(authMiddleware(middleware.ErrorHandler(handlers.ChangePassword)))))
	// operadorRole allows operador and admin; auditor may only read.
	operadorRole := middleware.RequireRole("operador", "admin")

	http.Handle("/api/tags", opts(middleware.LoggingMiddleware(authMiddleware(middleware.ErrorHandler(handlers.GetTags)))))
	http.Handle("/api/tags/create", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.CreateTag))))))
	http.Handle("/api/tags/delete", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.DeleteTag))))))
	http.Handle("/api/current-values", opts(middleware.LoggingMiddleware(authMiddleware(middleware.ErrorHandler(handlers.GetCurrentValues)))))
	http.Handle("/api/reconcile", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.ReconcileData))))))
	http.Handle("/api/reconcile/history", opts(middleware.LoggingMiddleware(authMiddleware(middleware.ErrorHandler(handlers.GetReconciliationHistory)))))
	http.Handle("/api/reconcile/export", opts(middleware.LoggingMiddleware(authMiddleware(middleware.ErrorHandler(handlers.ExportReconciliationHistory)))))
	http.Handle("/api/reconcile/export/pdf", opts(middleware.LoggingMiddleware(authMiddleware(middleware.ErrorHandler(handlers.ExportReconciliationHistoryPDF)))))
	http.Handle("/api/dashboard/stats", opts(middleware.LoggingMiddleware(authMiddleware(middleware.ErrorHandler(handlers.GetDashboardStats)))))
	http.Handle("/api/audit-logs", opts(middleware.LoggingMiddleware(authMiddleware(middleware.ErrorHandler(handlers.ListAuditLogs)))))
	http.Handle("/api/workspaces", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.Workspaces))))))
	http.Handle("/api/workspaces/", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.WorkspaceByID))))))

	// API V2 — tenant-scoped industrial hierarchy.
	http.Handle("/api/v2/sites", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.SitesV2))))))
	http.Handle("/api/v2/sites/", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.SiteByIDV2))))))
	http.Handle("/api/v2/units", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.UnitsV2))))))
	http.Handle("/api/v2/units/", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.UnitByIDV2))))))
	http.Handle("/api/v2/equipment", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.EquipmentV2))))))
	http.Handle("/api/v2/equipment/", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.EquipmentByIDV2))))))

	// Per-reconciliation exports.
	http.Handle("/api/reconciliations/", opts(middleware.LoggingMiddleware(authMiddleware(middleware.ErrorHandler(handlers.ReconciliationByIDRouter)))))

	// Admin-only endpoints for user management and role assignment.
	adminRole := middleware.RequireRole("admin")
	http.Handle("/api/admin/users", opts(middleware.LoggingMiddleware(authMiddleware(adminRole(middleware.ErrorHandler(handlers.ListUsers))))))
	http.Handle("/api/admin/users/", opts(middleware.LoggingMiddleware(authMiddleware(adminRole(middleware.ErrorHandler(handlers.UpdateUserRole))))))
	http.Handle("/api/ws", http.HandlerFunc(handlers.HandleWebsocket))

	// Ingest endpoints — tag value push + De-Para mappings.
	http.Handle("/api/ingest/values", opts(middleware.LoggingMiddleware(ingestAuth(operadorRole(middleware.ErrorHandler(handlers.IngestTagValue))))))
	http.Handle("/api/ingest/mappings", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.ListExternalTagMappings))))))
	http.Handle("/api/ingest/mappings/create", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.CreateExternalTagMapping))))))

	// API Keys — allow operators to manage ingest secrets.
	http.Handle("/api/api-keys", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.ListAPIKeys))))))
	http.Handle("/api/api-keys/create", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.CreateAPIKey))))))
	http.Handle("/api/api-keys/", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.RevokeAPIKey))))))

	// Connectivity dashboard — public within auth.
	http.Handle("/api/connectivity/status", opts(middleware.LoggingMiddleware(authMiddleware(middleware.ErrorHandler(handlers.GetConnectivityStatus)))))

	// Enterprise Intelligence, Closings, Connectors & Bulk APIs.
	http.Handle("/api/financial/impact", opts(middleware.LoggingMiddleware(authMiddleware(middleware.ErrorHandler(handlers.EvaluateFinancialImpact)))))
	http.Handle("/api/drift/analyze", opts(middleware.LoggingMiddleware(authMiddleware(middleware.ErrorHandler(handlers.AnalyzeSensorDrift)))))
	http.Handle("/api/efficiency/kpis", opts(middleware.LoggingMiddleware(authMiddleware(middleware.ErrorHandler(handlers.ComputeEfficiencyKPIs)))))
	http.Handle("/api/copilot/diagnose", opts(middleware.LoggingMiddleware(authMiddleware(middleware.ErrorHandler(handlers.AskProcessCopilot)))))
	http.Handle("/api/simulator/what-if", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.RunWhatIfSimulation))))))
	http.Handle("/api/thermo/convert", opts(middleware.LoggingMiddleware(authMiddleware(middleware.ErrorHandler(handlers.ConvertStreamProperties)))))
	http.Handle("/api/bulk/import-topology", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.ImportTopologyCSV))))))
	http.Handle("/api/bulk/batch-reconcile", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.RunBatchReconciliationCSV))))))
	http.Handle("/api/closings", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.Closings))))))
	http.Handle("/api/closings/", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.ClosingByID))))))
	http.Handle("/api/connectors/supported", opts(middleware.LoggingMiddleware(authMiddleware(middleware.ErrorHandler(handlers.ListSupportedConnectors)))))
	http.Handle("/api/connectors/test", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.TestConnectorConnection))))))
	http.Handle("/api/connectors/preview", opts(middleware.LoggingMiddleware(authMiddleware(operadorRole(middleware.ErrorHandler(handlers.PreviewConnectorReadings))))))

	http.Handle("/healthz", middleware.LoggingMiddleware(middleware.ErrorHandler(handlers.HealthCheck)))

	// Swagger UI
	http.Handle("/swagger/", httpSwagger.WrapHandler)

	// Create and configure the HTTP server.
	server := &http.Server{
		Addr:         ":" + cfg.ServerPort,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Channel to listen for operating system signals for graceful shutdown.
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	// Start the server in a separate goroutine.
	go func() {
		slog.Info("Server starting", "port", cfg.ServerPort)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("Failed to start server", "error", err)
			os.Exit(1)
		}
	}()

	// Block until a shutdown signal is received.
	sig := <-sigChan
	workerCancel() // Stop background workers before shutting down HTTP.
	slog.Info("Received shutdown signal, initiating graceful shutdown...", "signal", sig)

	// Create a context with a timeout to allow for graceful shutdown.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Attempt to gracefully shut down the server.
	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("Server shutdown failed", "error", err)
		os.Exit(1)
	}

	slog.Info("Server shut down successfully.")
}
