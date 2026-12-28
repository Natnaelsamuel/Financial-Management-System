package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/accounting"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/audit"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/auth"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/banking"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/company"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/partners"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/config"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/db"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/email"
	"github.com/Natnaelsamuel/Financial-Management-System/api/internal/platform/httpapi"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer pool.Close()

	router := httpapi.New(logger, pool.Ping)
	mailer := email.SMTP{Addr: cfg.SMTPAddr, From: cfg.SMTPFrom}
	companies := company.NewService(pool, cfg.CompanyApprovalRequired)
	authService := auth.NewService(pool, cfg.AuthJWTKey, cfg.SelfSignupEnabled, mailer, companies, cfg.WebPublicURL)
	sessions := auth.NewHandler(authService, logger)
	sessions.Register(router)
	companyHandler := company.NewHandler(companies, sessions, authService, mailer, logger)
	companyHandler.Register(router)
	logs := audit.NewHandler(pool, logger)
	companyHandler.RegisterAudit(router, logs)
	companyHandler.RegisterPlatform(router, logs)
	acctService := accounting.NewService(
		pool,
		companies,
		accounting.WithTaxRateUsageChecker(partners.IsTaxRateUsed),
		accounting.WithLinkedAccountChecker(banking.IsAccountLinked),
		accounting.WithClearedLineChecker(banking.FindClearedReconciliations),
		accounting.WithBankPostingGuard(banking.CheckBankPostingDate),
	)
	accounting.NewHandler(acctService, logger).Register(router, sessions.Authenticate, companyHandler)
	partnerService := partners.NewService(pool, companies, acctService)
	partners.RegisterBatchItemTypes(acctService, partnerService)
	partners.NewHandler(partnerService, logger).Register(router, sessions.Authenticate, companyHandler)
	bankingService := banking.NewService(pool, companies, acctService)
	banking.RegisterBatchItemTypes(acctService, bankingService)
	banking.NewHandler(bankingService, logger).Register(router, sessions.Authenticate, companyHandler)
	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       time.Minute,
	}
	serverDone := make(chan error, 1)
	go func() {
		logger.Info("starting HTTP server", "address", cfg.HTTPAddr)
		serverDone <- server.ListenAndServe()
	}()

	select {
	case err := <-serverDone:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return err
		}
		err := <-serverDone
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
