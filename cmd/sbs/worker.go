package main

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"

	"github.com/clintabrown/sbs/internal/adapter/postgres"
	"github.com/clintabrown/sbs/internal/app/transferworker"
	"github.com/clintabrown/sbs/internal/config"
	"github.com/clintabrown/sbs/internal/domain"
	"github.com/clintabrown/sbs/internal/observability"
)

func runWorker(ctx context.Context) error {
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

	lock, err := postgres.AcquireWorkerLock(ctx, db)
	if errors.Is(err, postgres.ErrWorkerRunning) {
		logger.Warn("another worker is running; stopping")
		return nil
	}

	if err != nil {
		return err
	}
	defer lock.Release()

	service := transferworker.NewService(
		postgres.NewTransferWorkerRepository(db),
		transferworker.Options{
			ChunkSize: cfg.ChunkSize,
			Maximum:   domain.Money(cfg.MaxTransferCents),
			Minimum:   domain.Money(cfg.MinTransferCents),
		},
		logger,
	)

	if err := service.Recover(ctx); err != nil {
		return err
	}

	logger.Info("worker started")
	if err := service.Run(ctx); err != nil {
		return err
	}
	logger.Info("worker stopped")

	return nil
}
