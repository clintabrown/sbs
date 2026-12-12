package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/clintabrown/sbs/internal/adapter/httpapi"
	"github.com/clintabrown/sbs/internal/adapter/postgres"
	"github.com/clintabrown/sbs/internal/app/accountread"
	"github.com/clintabrown/sbs/internal/app/openingbalance"
	"github.com/clintabrown/sbs/internal/app/transferfile"
	"github.com/clintabrown/sbs/internal/app/transferread"
	"github.com/clintabrown/sbs/internal/auth"
	"github.com/clintabrown/sbs/internal/config"
	"github.com/clintabrown/sbs/internal/observability"
	"github.com/clintabrown/sbs/internal/ratelimit"
)

func runAPI(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := observability.NewLogger(cfg.LogLevel)

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	server := httpapi.New(httpapi.Options{
		Accounts:          accountread.NewService(postgres.NewAccountReadRepository(db)),
		Addr:              cfg.HTTPAddr,
		Authenticator:     auth.NewService(postgres.NewTokenStore(db)),
		Logger:            logger,
		MaxUploadBytes:    cfg.MaxUploadBytes,
		OpeningBalances:   openingbalance.NewService(postgres.NewOpeningBalanceRepository(db), cfg.MaxFileRows),
		RateLimiter:       ratelimit.New(cfg.RateLimitPerMinute, cfg.RateLimitBurst),
		Readiness:         postgres.NewReadiness(db),
		TLSCertFile:       cfg.TLSCertFile,
		TLSKeyFile:        cfg.TLSKeyFile,
		TransferFiles:     transferfile.NewService(postgres.NewTransferUploadRepository(db), cfg.MaxFileRows),
		TransferReads:     transferread.NewService(postgres.NewTransferReadRepository(db)),
		UploadRateLimiter: ratelimit.New(cfg.UploadsPerMinute, 1),
	})

	serveErr := make(chan error, 1)
	go func() { serveErr <- server.ListenAndServe() }()

	scheme := "http"
	if cfg.TLSCertFile != "" {
		scheme = "https"
	}
	logger.Info("api started", "addr", cfg.HTTPAddr, "scheme", scheme)

	select {
	case <-ctx.Done():
		logger.Info("shutdown requested")
	case err := <-serveErr:
		if err != nil {
			return fmt.Errorf("serve: %w", err)
		}
		return nil
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)

	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}

	logger.Info("api stopped")
	return nil
}
