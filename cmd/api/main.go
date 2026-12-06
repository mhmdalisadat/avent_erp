package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/avent_erp/internal/config"
	"github.com/avent_erp/internal/platform/db"
	"github.com/avent_erp/internal/platform/logx"
	"github.com/avent_erp/internal/server"

	_ "github.com/avent_erp/internal/docs"
)

// @title           AventERP API
// @version         1.0
// @description     Modular ERP accounting core — Phase 5 Financial Reports.
// @termsOfService  http://swagger.io/terms/

// @contact.name   AventERP
// @contact.email  support@avent.local

// @license.name  Proprietary

// @host      erp.aventco.ir
// @BasePath  /
// @schemes   https http

// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Type "Bearer" followed by a space and JWT token.

// @securityDefinitions.apikey ApiKeyAuth
// @in header
// @name X-Api-Key
// @description Shop integration key (aerp_…).

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config load failed", "err", err)
		os.Exit(1)
	}
	logx.Setup(cfg.AppEnv)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("database connect failed", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	srv := server.New(cfg, pool)
	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           srv.Router(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		slog.Info("server listening",
			"addr", cfg.HTTPAddr,
			"env", cfg.AppEnv,
			"ui", "http://localhost"+cfg.HTTPAddr+"/",
			"swagger", "http://localhost"+cfg.HTTPAddr+"/swagger/index.html",
		)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server failed", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		slog.Error("shutdown failed", "err", err)
	}
}
