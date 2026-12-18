package transport

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

// DefaultTimeout bounds one-shot API calls. Watch streams build their own
// (timeout-free) dialer from TLSConfig instead of using this.
const DefaultTimeout = 30 * time.Second

// TLSConfig builds a *tls.Config honoring, in order: insecure (skip verify, for
// self-signed test servers) or a CA bundle. caCert may be inline PEM text or a
// path to a PEM file; empty with insecure=false uses the system roots. It is the
// single place rancher-tui configures TLS for Rancher, shared by the HTTP client
// and the watch dialer.
func TLSConfig(caCert string, insecure bool) (*tls.Config, error) {
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if insecure {
		cfg.InsecureSkipVerify = true
		return cfg, nil
	}
	if caCert == "" {
		return cfg, nil
	}
	pem := []byte(caCert)
	if !strings.Contains(caCert, "-----BEGIN") {
		b, err := os.ReadFile(caCert)
		if err != nil {
			return nil, fmt.Errorf("reading CA cert: %w", err)
		}
		pem = b
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("no valid certificates in CA bundle")
	}
	cfg.RootCAs = pool
	return cfg, nil
}

// NewHTTPClient builds an *http.Client for one-shot Rancher API calls with the
// given TLS settings (see TLSConfig) and DefaultTimeout.
func NewHTTPClient(caCert string, insecure bool) (*http.Client, error) {
	cfg, err := TLSConfig(caCert, insecure)
	if err != nil {
		return nil, err
	}
	return &http.Client{
		Timeout:   DefaultTimeout,
		Transport: &http.Transport{TLSClientConfig: cfg},
	}, nil
}

// NewDoer builds a fully-configured Doer for one Rancher server: an HTTP client
// and a matching TLS config (so one-shot calls and the watch websocket share the
// same CA/insecure settings). caCert is inline PEM or a path; insecure skips
// verification for self-signed servers. This is the single constructor the
// connection manager uses per Rancher.
func NewDoer(baseURL, token, caCert string, insecure bool) (*Doer, error) {
	cfg, err := TLSConfig(caCert, insecure)
	if err != nil {
		return nil, err
	}
	return &Doer{
		BaseURL: baseURL,
		Token:   token,
		HTTP:    &http.Client{Timeout: DefaultTimeout, Transport: &http.Transport{TLSClientConfig: cfg}},
		TLS:     cfg,
	}, nil
}
