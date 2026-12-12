package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"
)

const (
	defaultHealthURL = "http://localhost:8080/health"
	healthTimeout    = 3 * time.Second
)

func runHealthcheck(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("healthcheck", flag.ContinueOnError)
	url := fs.String("url", defaultHealthURL, "health endpoint")
	caCert := fs.String("cacert", "", "CA certificate file to trust")
	if err := fs.Parse(args); err != nil {
		return err
	}

	client, err := healthClient(*caCert)
	if err != nil {
		return err
	}
	return checkHealth(ctx, client, *url)
}

// healthClient creates the client. It trusts caCert when the file is given.
func healthClient(caCert string) (*http.Client, error) {
	client := &http.Client{Timeout: healthTimeout}
	if caCert == "" {
		return client, nil
	}

	pem, err := os.ReadFile(caCert) //nolint:gosec // the path is an operator argument
	if err != nil {
		return nil, fmt.Errorf("read ca certificate: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("ca certificate %q contains no certificates", caCert)
	}
	client.Transport = &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12},
	}
	return client, nil
}

func checkHealth(ctx context.Context, client *http.Client, target string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil) //nolint:gosec // the URL is an operator argument
	if err != nil {
		return fmt.Errorf("health check: %w", err)
	}

	resp, err := client.Do(req) //nolint:gosec // the URL is an operator argument
	if err != nil {
		return fmt.Errorf("health check: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health check: unexpected status %d", resp.StatusCode)
	}
	return nil
}
