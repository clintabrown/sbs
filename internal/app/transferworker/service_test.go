package transferworker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/clintabrown/sbs/internal/domain"
)

// chunkStep is the result of one ProcessChunk call.
type chunkStep struct {
	err      error
	progress Progress
}

// claimResult is the result of one ClaimNext call.
type claimResult struct {
	err  error
	file File
	ok   bool
}

// fakeStore records the calls of the service.
type fakeStore struct {
	cancel              func()
	chunkCalls          int
	chunkFileIDs        []string
	chunks              []chunkStep
	claims              []claimResult
	completeCalled      bool
	completeErr         error
	failCalled          bool
	failErr             error
	reconcileErr        error
	reconcileMismatches []Mismatch
	reconciled          bool
	requeueCount        int
	requeueErr          error
	requeued            bool
}

func (f *fakeStore) ClaimNext(context.Context) (File, bool, error) {
	if len(f.claims) == 0 {
		if f.cancel != nil {
			f.cancel()
		}

		return File{}, false, nil
	}

	next := f.claims[0]
	f.claims = f.claims[1:]

	return next.file, next.ok, next.err
}

func (f *fakeStore) Complete(context.Context, string) error {
	f.completeCalled = true

	return f.completeErr
}

func (f *fakeStore) Fail(context.Context, string) error {
	f.failCalled = true

	return f.failErr
}

func (f *fakeStore) ProcessChunk(_ context.Context, fileID string, _ Options) (Progress, error) {
	f.chunkCalls++
	f.chunkFileIDs = append(f.chunkFileIDs, fileID)

	if len(f.chunks) == 0 {
		return Progress{Done: true}, nil
	}

	step := f.chunks[0]
	f.chunks = f.chunks[1:]

	return step.progress, step.err
}

func (f *fakeStore) Reconcile(context.Context, string) ([]Mismatch, error) {
	f.reconciled = true

	return f.reconcileMismatches, f.reconcileErr
}

func (f *fakeStore) RequeueProcessing(context.Context) (int, error) {
	f.requeued = true

	return f.requeueCount, f.requeueErr
}

// testLogger returns a logger that drops its records.
func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// testService returns a service that does not sleep between retries.
func testService(store Store) Service {
	service := NewService(store, Options{ChunkSize: 10}, testLogger())
	service.pause = func(context.Context, time.Duration) error { return nil }

	return service
}

// transientError returns an error that the store classifies as transient.
func transientError() error {
	return errors.Join(ErrTransient, errors.New("database is down"))
}

// processWant is the expected outcome of one ProcessNext call.
type processWant struct {
	chunkCalls int
	completed  bool
	err        bool
	failed     bool
	mismatches int
	processed  bool
	reconciled bool
}

func TestService_ProcessNext_AppliesFiles(t *testing.T) {
	t.Parallel()

	file := File{ID: "file-1"}
	mismatch := Mismatch{AccountNumber: domain.AccountNumber("1111234522226789"), Ledger: 100, Stored: 90}

	tests := []struct {
		args struct {
			cancelled bool
		}
		fields struct {
			store *fakeStore
		}
		name string
		want processWant
	}{
		{
			name: "Reports no file when the queue is empty.",
			args: struct {
				cancelled bool
			}{},
			fields: struct {
				store *fakeStore
			}{store: &fakeStore{}},
			want: processWant{},
		},
		{
			name: "Applies every chunk and completes the file.",
			args: struct {
				cancelled bool
			}{},
			fields: struct {
				store *fakeStore
			}{store: &fakeStore{
				chunks: []chunkStep{
					{progress: Progress{Accepted: 1, CheckpointRow: 1}},
					{progress: Progress{Accepted: 1, CheckpointRow: 2, Done: true, Rejected: 1}},
				},
				claims:              []claimResult{{file: file, ok: true}},
				reconcileMismatches: []Mismatch{mismatch},
			}},
			want: processWant{
				chunkCalls: 2,
				completed:  true,
				mismatches: 1,
				processed:  true,
				reconciled: true,
			},
		},
		{
			name: "Retries a transient chunk error.",
			args: struct {
				cancelled bool
			}{},
			fields: struct {
				store *fakeStore
			}{store: &fakeStore{
				chunks: []chunkStep{
					{err: transientError()},
					{progress: Progress{Done: true}},
				},
				claims: []claimResult{{file: file, ok: true}},
			}},
			want: processWant{
				chunkCalls: 2,
				completed:  true,
				processed:  true,
				reconciled: true,
			},
		},
		{
			name: "Stops after the retry limit.",
			args: struct {
				cancelled bool
			}{},
			fields: struct {
				store *fakeStore
			}{store: &fakeStore{
				chunks: []chunkStep{
					{err: transientError()},
					{err: transientError()},
					{err: transientError()},
					{err: transientError()},
					{err: transientError()},
				},
				claims: []claimResult{{file: file, ok: true}},
			}},
			want: processWant{
				chunkCalls: retryAttempts,
				err:        true,
				processed:  true,
			},
		},
		{
			name: "Does not retry a permanent error.",
			args: struct {
				cancelled bool
			}{},
			fields: struct {
				store *fakeStore
			}{store: &fakeStore{
				chunks: []chunkStep{{err: errors.New("row is malformed")}},
				claims: []claimResult{{file: file, ok: true}},
			}},
			want: processWant{
				chunkCalls: 1,
				err:        true,
				failed:     true,
				processed:  true,
			},
		},
		{
			name: "Records a failure even when the update fails.",
			args: struct {
				cancelled bool
			}{},
			fields: struct {
				store *fakeStore
			}{store: &fakeStore{
				chunks:  []chunkStep{{err: errors.New("row is malformed")}},
				claims:  []claimResult{{file: file, ok: true}},
				failErr: errors.New("update is denied"),
			}},
			want: processWant{
				chunkCalls: 1,
				err:        true,
				failed:     true,
				processed:  true,
			},
		},
		{
			name: "Leaves the file processing when the context ends.",
			args: struct {
				cancelled bool
			}{cancelled: true},
			fields: struct {
				store *fakeStore
			}{store: &fakeStore{
				chunks: []chunkStep{{err: context.Canceled}},
				claims: []claimResult{{file: file, ok: true}},
			}},
			want: processWant{
				chunkCalls: 1,
				processed:  true,
			},
		},
		{
			name: "Reports a claim error.",
			args: struct {
				cancelled bool
			}{},
			fields: struct {
				store *fakeStore
			}{store: &fakeStore{claims: []claimResult{{err: errors.New("database is down")}}}},
			want: processWant{err: true},
		},
		{
			name: "Ignores a claim error when the context ends.",
			args: struct {
				cancelled bool
			}{cancelled: true},
			fields: struct {
				store *fakeStore
			}{store: &fakeStore{claims: []claimResult{{err: context.Canceled}}}},
			want: processWant{},
		},
		{
			name: "Reports a completion error.",
			args: struct {
				cancelled bool
			}{},
			fields: struct {
				store *fakeStore
			}{store: &fakeStore{
				chunks:      []chunkStep{{progress: Progress{Done: true}}},
				claims:      []claimResult{{file: file, ok: true}},
				completeErr: errors.New("database is down"),
			}},
			want: processWant{
				chunkCalls: 1,
				completed:  true,
				err:        true,
				processed:  true,
			},
		},
		{
			name: "Reports a reconciliation error.",
			args: struct {
				cancelled bool
			}{},
			fields: struct {
				store *fakeStore
			}{store: &fakeStore{
				chunks:       []chunkStep{{progress: Progress{Done: true}}},
				claims:       []claimResult{{file: file, ok: true}},
				reconcileErr: errors.New("database is down"),
			}},
			want: processWant{
				chunkCalls: 1,
				completed:  true,
				err:        true,
				processed:  true,
				reconciled: true,
			},
		},
		{
			name: "Ignores a completion error when the context ends.",
			args: struct {
				cancelled bool
			}{cancelled: true},
			fields: struct {
				store *fakeStore
			}{store: &fakeStore{
				chunks:      []chunkStep{{progress: Progress{Done: true}}},
				claims:      []claimResult{{file: file, ok: true}},
				completeErr: context.Canceled,
			}},
			want: processWant{
				chunkCalls: 1,
				completed:  true,
				processed:  true,
			},
		},
		{
			name: "Ignores a reconciliation error when the context ends.",
			args: struct {
				cancelled bool
			}{cancelled: true},
			fields: struct {
				store *fakeStore
			}{store: &fakeStore{
				chunks:       []chunkStep{{progress: Progress{Done: true}}},
				claims:       []claimResult{{file: file, ok: true}},
				reconcileErr: context.Canceled,
			}},
			want: processWant{
				chunkCalls: 1,
				completed:  true,
				processed:  true,
				reconciled: true,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			if tt.args.cancelled {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}

			res, err := testService(tt.fields.store).ProcessNext(ctx)

			if tt.want.err != (err != nil) {
				t.Fatalf("ProcessNext() error = %v, wantErr %t", err, tt.want.err)
			}

			if res.Processed != tt.want.processed {
				t.Errorf("ProcessNext() processed = %t, want %t", res.Processed, tt.want.processed)
			}

			if len(res.Mismatches) != tt.want.mismatches {
				t.Errorf("ProcessNext() mismatches = %d, want %d", len(res.Mismatches), tt.want.mismatches)
			}

			if tt.fields.store.chunkCalls != tt.want.chunkCalls {
				t.Errorf("ProcessChunk() calls = %d, want %d", tt.fields.store.chunkCalls, tt.want.chunkCalls)
			}

			if tt.fields.store.completeCalled != tt.want.completed {
				t.Errorf("Complete() called = %t, want %t", tt.fields.store.completeCalled, tt.want.completed)
			}

			if tt.fields.store.failCalled != tt.want.failed {
				t.Errorf("Fail() called = %t, want %t", tt.fields.store.failCalled, tt.want.failed)
			}

			if tt.fields.store.reconciled != tt.want.reconciled {
				t.Errorf("Reconcile() called = %t, want %t", tt.fields.store.reconciled, tt.want.reconciled)
			}
		})
	}
}

func TestService_Recover_RequeuesFiles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		fields struct {
			store *fakeStore
		}
		name string
		want struct {
			err      bool
			requeued bool
		}
	}{
		{
			name: "Requeues interrupted files.",
			fields: struct {
				store *fakeStore
			}{store: &fakeStore{requeueCount: 2}},
			want: struct {
				err      bool
				requeued bool
			}{requeued: true},
		},
		{
			name: "Reports a requeue error.",
			fields: struct {
				store *fakeStore
			}{store: &fakeStore{requeueErr: errors.New("database is down")}},
			want: struct {
				err      bool
				requeued bool
			}{err: true, requeued: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := testService(tt.fields.store).Recover(context.Background())

			if tt.want.err != (err != nil) {
				t.Fatalf("Recover() error = %v, wantErr %t", err, tt.want.err)
			}

			if tt.fields.store.requeued != tt.want.requeued {
				t.Errorf("RequeueProcessing() called = %t, want %t", tt.fields.store.requeued, tt.want.requeued)
			}
		})
	}
}

func TestService_Run_ProcessesFiles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args struct {
			cancelled bool
		}
		fields struct {
			store *fakeStore
		}
		name string
		want struct {
			err bool
		}
	}{
		{
			name: "Stops before a claim when the context ends.",
			args: struct {
				cancelled bool
			}{cancelled: true},
			fields: struct {
				store *fakeStore
			}{store: &fakeStore{}},
			want: struct {
				err bool
			}{},
		},
		{
			name: "Processes a file and stops when the context ends.",
			fields: struct {
				store *fakeStore
			}{store: &fakeStore{
				chunks:              []chunkStep{{progress: Progress{Accepted: 1, CheckpointRow: 1, Done: true}}},
				claims:              []claimResult{{file: File{ID: "file-1"}, ok: true}},
				reconcileMismatches: []Mismatch{{AccountNumber: domain.AccountNumber("1111234522226789"), Ledger: 100, Stored: 90}},
			}},
			want: struct {
				err bool
			}{},
		},
		{
			name: "Continues after a file error.",
			fields: struct {
				store *fakeStore
			}{store: &fakeStore{
				chunks: []chunkStep{{err: errors.New("row is malformed")}},
				claims: []claimResult{{file: File{ID: "file-1"}, ok: true}},
			}},
			want: struct {
				err bool
			}{},
		},
		{
			name: "Stops on a claim error.",
			fields: struct {
				store *fakeStore
			}{store: &fakeStore{
				claims: []claimResult{{err: errors.New("database is down")}},
			}},
			want: struct {
				err bool
			}{err: true},
		},
		{
			name: "Stops after the retry limit.",
			fields: struct {
				store *fakeStore
			}{store: &fakeStore{
				chunks: []chunkStep{
					{err: transientError()},
					{err: transientError()},
					{err: transientError()},
					{err: transientError()},
					{err: transientError()},
				},
				claims: []claimResult{{file: File{ID: "file-1"}, ok: true}},
			}},
			want: struct {
				err bool
			}{err: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			if tt.args.cancelled {
				cancel()
			}

			// End the run when the fake has no more files to claim.
			tt.fields.store.cancel = cancel

			err := testService(tt.fields.store).Run(ctx)
			if tt.want.err != (err != nil) {
				t.Errorf("Run() error = %v, wantErr %t", err, tt.want.err)
			}
		})
	}
}

func TestWait_ReturnsAfterDelay(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args struct {
			cancelled bool
		}
		name string
		want struct {
			err bool
		}
	}{
		{
			name: "Returns nil after the delay.",
			args: struct {
				cancelled bool
			}{},
		},
		{
			name: "Returns the context error when the context ends.",
			args: struct {
				cancelled bool
			}{cancelled: true},
			want: struct {
				err bool
			}{err: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := context.Background()
			if tt.args.cancelled {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}

			err := wait(ctx, time.Millisecond)
			if tt.want.err != (err != nil) {
				t.Errorf("wait() error = %v, wantErr %t", err, tt.want.err)
			}
		})
	}
}
