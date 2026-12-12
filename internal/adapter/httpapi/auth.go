package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/clintabrown/sbs/internal/auth"
	"github.com/clintabrown/sbs/internal/domain"
)

// contextKey is a private key for request context values.
type contextKey int

// companyIDKey is the context key of the authenticated Company.
const companyIDKey contextKey = iota

// Authenticator authenticates a raw bearer token.
type Authenticator interface {
	Authenticate(ctx context.Context, raw string) (domain.CompanyID, error)
}

// RateLimiter limits requests for a key.
type RateLimiter interface {
	Allow(key string) (bool, time.Duration)
}

// withCompanyID returns a context with the authenticated Company.
func withCompanyID(ctx context.Context, companyID domain.CompanyID) context.Context {
	return context.WithValue(ctx, companyIDKey, companyID)
}

// companyIDFrom returns the authenticated Company of a request.
func companyIDFrom(ctx context.Context) domain.CompanyID {
	companyID, _ := ctx.Value(companyIDKey).(domain.CompanyID)

	return companyID
}

// authenticate rejects a request without a valid bearer token.
func authenticate(authenticator Authenticator, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if authenticator == nil {
			writeUnauthorized(w)
			return
		}

		raw, ok := bearerToken(r.Header.Get("Authorization"))
		if !ok {
			writeUnauthorized(w)
			return
		}

		companyID, err := authenticator.Authenticate(r.Context(), raw)
		if err != nil {
			if errors.Is(err, auth.ErrInvalidToken) {
				writeUnauthorized(w)
				return
			}

			writeInternalError(w)
			return
		}

		next.ServeHTTP(w, r.WithContext(withCompanyID(r.Context(), companyID)))
	})
}

// bearerToken returns the token of an Authorization header.
func bearerToken(header string) (string, bool) {
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}

	token = strings.TrimSpace(token)
	if token == "" || strings.ContainsAny(token, " \t") {
		return "", false
	}

	return token, true
}

// rateLimit rejects a request above the limit of its Company.
func rateLimit(limiter RateLimiter, next http.Handler) http.Handler {
	if limiter == nil {
		return next
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		allowed, wait := limiter.Allow(companyIDFrom(r.Context()).String())
		if allowed {
			next.ServeHTTP(w, r)
			return
		}

		w.Header().Set("Retry-After", retryAfter(wait))
		writeProblem(w, problem{
			Detail: "the rate limit is exceeded",
			Status: http.StatusTooManyRequests,
			Title:  "Too many requests",
		})
	})
}

// retryAfter returns a wait as whole seconds for the Retry-After header.
func retryAfter(wait time.Duration) string {
	seconds := int((wait + time.Second - 1) / time.Second)
	if seconds < 1 {
		seconds = 1
	}

	return strconv.Itoa(seconds)
}

// writeUnauthorized writes the one response for every failed authentication.
func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	writeProblem(w, problem{
		Detail: "a valid bearer token is required",
		Status: http.StatusUnauthorized,
		Title:  "Unauthorized",
	})
}
