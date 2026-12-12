// Package httpapi serves the HTTP API.
package httpapi

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/clintabrown/sbs/api"
)

const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 5 * time.Minute
	writeTimeout      = 30 * time.Second
	idleTimeout       = time.Minute
	readyTimeout      = 2 * time.Second
	hstsHeader        = "max-age=63072000; includeSubDomains"
)

// Readiness reports whether the service can accept traffic.
type Readiness interface {
	Ready(ctx context.Context) error
}

// Options configures the server.
type Options struct {
	Accounts          AccountReader
	Addr              string
	Authenticator     Authenticator
	Logger            *slog.Logger
	MaxUploadBytes    int64
	OpeningBalances   OpeningBalanceLoader
	RateLimiter       RateLimiter
	Readiness         Readiness
	TLSCertFile       string
	TLSKeyFile        string
	TransferFiles     TransferFiles
	TransferReads     TransferFileReader
	UploadRateLimiter RateLimiter
}

// Server is the HTTP API server.
type Server struct {
	httpServer  *http.Server
	tlsCertFile string
	tlsKeyFile  string
}

// New creates the API server and its routes.
func New(opts Options) *Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", handleHealth)
	mux.HandleFunc("GET /openapi.yaml", handleOpenAPI)
	mux.Handle("GET /ready", handleReady(opts.Readiness, opts.Logger))

	protect := func(next http.Handler) http.Handler {
		return authenticate(opts.Authenticator, rateLimit(opts.RateLimiter, next))
	}
	protectUpload := func(next http.Handler) http.Handler {
		return authenticate(opts.Authenticator,
			rateLimit(opts.RateLimiter, rateLimit(opts.UploadRateLimiter, next)))
	}

	if opts.OpeningBalances != nil {
		mux.Handle("POST /v0/opening-balances",
			protectUpload(handleOpeningBalances(opts.OpeningBalances, opts.MaxUploadBytes)))
	}
	if opts.TransferFiles != nil {
		mux.Handle("POST /v0/transfer-files",
			protectUpload(handleTransferFiles(opts.TransferFiles, opts.MaxUploadBytes)))
	}
	if opts.TransferReads != nil {
		mux.Handle("GET /v0/transfer-files/{id}",
			protect(handleTransferFile(opts.TransferReads)))
		mux.Handle("GET /v0/transfer-files/{id}/results",
			protect(handleTransferResults(opts.TransferReads)))
	}
	if opts.Accounts != nil {
		mux.Handle("GET /v0/accounts", protect(handleAccounts(opts.Accounts)))
		mux.Handle("GET /v0/accounts/{accountNumber}", protect(handleAccount(opts.Accounts)))
	}

	return &Server{
		httpServer: &http.Server{
			Addr:              opts.Addr,
			Handler:           requestLogger(opts.Logger, hsts(cors(mux))),
			ReadHeaderTimeout: readHeaderTimeout,
			ReadTimeout:       readTimeout,
			WriteTimeout:      writeTimeout,
			IdleTimeout:       idleTimeout,
			TLSConfig:         &tls.Config{MinVersion: tls.VersionTLS12},
		},
		tlsCertFile: opts.TLSCertFile,
		tlsKeyFile:  opts.TLSKeyFile,
	}
}

// ListenAndServe serves requests until Shutdown is called. It uses TLS when a
// certificate is configured.
func (s *Server) ListenAndServe() error {
	var err error
	if s.tlsCertFile != "" {
		err = s.httpServer.ListenAndServeTLS(s.tlsCertFile, s.tlsKeyFile)
	} else {
		err = s.httpServer.ListenAndServe()
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Shutdown stops the server and waits for active requests.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.httpServer.Shutdown(ctx)
}

// Handler returns the routes of the server.
func (s *Server) Handler() http.Handler {
	return s.httpServer.Handler
}

type statusResponse struct {
	Status string `json:"status"`
}

// cors permits browser clients, such as Swagger UI, to call the API.
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Expose-Headers", "Idempotent-Replayed, Location, Retry-After")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// hsts adds the Strict-Transport-Security header to HTTPS responses.
func hsts(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS != nil {
			w.Header().Set("Strict-Transport-Security", hstsHeader)
		}
		next.ServeHTTP(w, r)
	})
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, statusResponse{Status: "ok"})
}

// handleOpenAPI serves the OpenAPI contract of the service.
func handleOpenAPI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(api.OpenAPI)
}

func handleReady(readiness Readiness, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()

		if err := readiness.Ready(ctx); err != nil {
			logger.WarnContext(ctx, "readiness check failed", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, statusResponse{Status: "unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, statusResponse{Status: "ok"})
	}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
