// Package transferworker applies staged Transfer files to Accounts.
package transferworker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/clintabrown/sbs/internal/domain"
)

const (
	// failTimeout bounds the update that marks a file as failed.
	failTimeout = 5 * time.Second
	// initialRetryBackoff is the wait after the first transient chunk error.
	initialRetryBackoff = 100 * time.Millisecond
	// maxRetryBackoff caps the wait between chunk attempts.
	maxRetryBackoff = 5 * time.Second
	// pollInterval is the wait between claims when no Transfer file waits.
	pollInterval = time.Second
	// retryAttempts is the number of tries of one chunk.
	retryAttempts = 5
)

// ErrTransient marks an error that can succeed on a retry.
var ErrTransient = errors.New("transient error")

// File is a claimed Transfer file.
type File struct {
	AcceptedCount int
	CheckpointRow int
	CompanyID     domain.CompanyID
	ID            string
	RejectedCount int
	RowCount      int
}

// Mismatch is an Account whose stored balance differs from its Ledger entries.
type Mismatch struct {
	AccountNumber domain.AccountNumber
	Ledger        domain.Money
	Stored        domain.Money
}

// Options configures the processing of Transfer file rows.
type Options struct {
	ChunkSize int
	Maximum   domain.Money
	Minimum   domain.Money
}

// Progress is the state of a Transfer file after one chunk.
type Progress struct {
	Accepted      int
	CheckpointRow int
	Done          bool
	Rejected      int
}

// Result is the outcome of one processing step.
type Result struct {
	Mismatches []Mismatch
	Processed  bool
}

// Store reads and applies Transfer files.
type Store interface {
	ClaimNext(ctx context.Context) (File, bool, error)
	Complete(ctx context.Context, fileID string) error
	Fail(ctx context.Context, fileID string) error
	ProcessChunk(ctx context.Context, fileID string, options Options) (Progress, error)
	Reconcile(ctx context.Context, fileID string) ([]Mismatch, error)
	RequeueProcessing(ctx context.Context) (int, error)
}

// Service applies queued Transfer files.
type Service struct {
	logger  *slog.Logger
	options Options
	pause   func(context.Context, time.Duration) error
	store   Store
}

// NewService creates a Transfer worker service.
func NewService(store Store, options Options, logger *slog.Logger) Service {
	return Service{logger: logger, options: options, pause: wait, store: store}
}

// ProcessNext claims and applies one Transfer file.
// It reports no processed file when the queue is empty.
func (s Service) ProcessNext(ctx context.Context) (Result, error) {
	file, ok, err := s.store.ClaimNext(ctx)
	if err != nil {
		if stopped(ctx, err) {
			return Result{}, nil
		}

		return Result{}, err
	}

	if !ok {
		return Result{}, nil
	}

	progress, err := s.applyFile(ctx, file.ID)
	if err != nil {
		if stopped(ctx, err) {
			return Result{Processed: true}, nil
		}

		// A transient error keeps the file processing. A restart recovers it.
		if !errors.Is(err, ErrTransient) {
			s.markFailed(ctx, file.ID)
		}

		return Result{Processed: true}, err
	}

	return s.complete(ctx, file.ID, progress)
}

// complete marks the file completed, logs it and reconciles its balances.
func (s Service) complete(ctx context.Context, fileID string, progress Progress) (Result, error) {
	if err := s.store.Complete(ctx, fileID); err != nil {
		if stopped(ctx, err) {
			return Result{Processed: true}, nil
		}

		return Result{Processed: true}, err
	}

	s.logger.Info("transfer file completed",
		"transfer_file", fileID,
		"accepted", progress.Accepted,
		"rejected", progress.Rejected,
	)

	mismatches, err := s.store.Reconcile(ctx, fileID)
	if err != nil {
		if stopped(ctx, err) {
			return Result{Processed: true}, nil
		}

		return Result{Processed: true}, err
	}

	return Result{Mismatches: mismatches, Processed: true}, nil
}

// Recover returns interrupted Transfer files to the queue.
// The worker resumes each file after its checkpoint.
func (s Service) Recover(ctx context.Context) error {
	count, err := s.store.RequeueProcessing(ctx)
	if err != nil {
		return err
	}

	if count > 0 {
		s.logger.Info("requeued interrupted transfer files", "count", count)
	}

	return nil
}

// Run processes Transfer files until the context ends.
// A failed file does not stop the worker. A transient error after the retries does.
func (s Service) Run(ctx context.Context) error {
	for {
		if ctx.Err() != nil {
			return nil
		}

		result, err := s.ProcessNext(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}

			s.logger.Error("transfer file failed", "error", err)

			if !result.Processed || errors.Is(err, ErrTransient) {
				return err
			}

			continue
		}

		s.logMismatches(result.Mismatches)

		if result.Processed {
			continue
		}

		if wait(ctx, pollInterval) != nil {
			return nil
		}
	}
}

// applyChunk applies one chunk and retries a transient error with backoff.
func (s Service) applyChunk(ctx context.Context, fileID string) (Progress, error) {
	backoff := initialRetryBackoff

	for attempt := 1; ; attempt++ {
		progress, err := s.store.ProcessChunk(ctx, fileID, s.options)
		if err == nil {
			return progress, nil
		}

		if ctx.Err() != nil {
			return Progress{}, ctx.Err()
		}

		if !errors.Is(err, ErrTransient) || attempt >= retryAttempts {
			return Progress{}, err
		}

		s.logger.Warn("retrying transfer file chunk",
			"transfer_file", fileID,
			"attempt", attempt,
			"backoff", backoff,
			"error", err,
		)

		if err := s.pause(ctx, backoff); err != nil {
			return Progress{}, err
		}

		backoff = min(backoff*2, maxRetryBackoff)
	}
}

// applyFile applies every remaining chunk of the file.
func (s Service) applyFile(ctx context.Context, fileID string) (Progress, error) {
	var progress Progress

	for !progress.Done {
		next, err := s.applyChunk(ctx, fileID)
		if err != nil {
			return Progress{}, err
		}

		progress = next
	}

	return progress, nil
}

// logMismatches reports each Account whose balance differs from its Ledger entries.
func (s Service) logMismatches(mismatches []Mismatch) {
	for _, mismatch := range mismatches {
		s.logger.Error("account balance does not match the ledger",
			"account", mismatch.AccountNumber,
			"ledger_cents", mismatch.Ledger.Cents(),
			"stored_cents", mismatch.Stored.Cents(),
		)
	}
}

// markFailed records a file that stopped with a permanent error.
func (s Service) markFailed(ctx context.Context, fileID string) {
	updateCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), failTimeout)
	defer cancel()

	if err := s.store.Fail(updateCtx, fileID); err != nil {
		s.logger.Error("mark transfer file failed", "transfer_file", fileID, "error", err)
	}
}

// stopped reports whether the context ended while err happened.
func stopped(ctx context.Context, err error) bool {
	return err != nil && ctx.Err() != nil
}

// wait sleeps for the delay or until the context ends.
func wait(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
