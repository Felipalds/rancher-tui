package rancher

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// ConnectOptions configures a headless connect: a username/password login against
// a Rancher auth provider, used to mint a long-lived API key without a web UI or
// an interactive prompt. Intended for the local provider (admin + bootstrap
// password on a freshly created Rancher) and LDAP/AD; browser-based providers
// (OIDC/SAML/GitHub) cannot be driven this way.
type ConnectOptions struct {
	URL      string
	Username string // defaults to "admin"
	Password string
	Provider string // defaults to "local"
	CACert   string // a CA PEM, or a path to one; empty uses the system roots
	Insecure bool   // skip TLS verification (self-signed test servers)

	TokenDescription string // description for the minted API key
}

// HeadlessToken logs in with username/password and returns a newly minted API
// key (access:secret). It performs two HTTP calls — the public provider login,
// then a token create with the session token — and never logs the credentials.
func HeadlessToken(ctx context.Context, opts ConnectOptions) (string, error) {
	if strings.TrimSpace(opts.Password) == "" {
		return "", fmt.Errorf("password is required")
	}
	user := opts.Username
	if user == "" {
		user = "admin"
	}
	desc := opts.TokenDescription
	if desc == "" {
		desc = "rancher-tui"
	}
	base := strings.TrimRight(opts.URL, "/")

	client, err := httpClient(opts.CACert, opts.Insecure)
	if err != nil {
		return "", err
	}

	// 1. Provider login -> session token.
	session, err := postForToken(ctx, client, base+loginPath(opts.Provider)+"?action=login", "", map[string]any{
		"username":     user,
		"password":     opts.Password,
		"responseType": "token",
	})
	if err != nil {
		return "", fmt.Errorf("login: %w", err)
	}

	// 2. Mint a described API key using the session token.
	key, err := postForToken(ctx, client, base+"/v3/token", session, map[string]any{
		"type":        "token",
		"description": desc,
		"ttl":         0,
	})
	if err != nil {
		return "", fmt.Errorf("create api key: %w", err)
	}
	return key, nil
}

// FetchCACert fetches a Rancher server's CA bundle from its public /cacerts
// endpoint (served even behind a self-signed cert). Pass insecure=true for a
// self-signed server. The returned PEM can be handed to `auth login --cacert` so
// subsequent API calls verify TLS correctly. Returns an error if no certificate
// is served (e.g. the server already uses a publicly-trusted cert).
func FetchCACert(ctx context.Context, url string, insecure bool) (string, error) {
	client, err := httpClient("", insecure)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(url, "/")+"/cacerts", nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	buf := new(strings.Builder)
	if _, err := io.Copy(buf, resp.Body); err != nil {
		return "", err
	}
	pem := strings.TrimSpace(buf.String())
	if !strings.Contains(pem, "-----BEGIN CERTIFICATE-----") {
		return "", fmt.Errorf("no CA certificate served at /cacerts")
	}
	return pem, nil
}

// loginPath returns the public login path for a provider. The local provider is
// well-known; others follow Rancher's "<type>Providers/<config>" shape as a
// best effort (names like activeDirectory/openLdap may need an explicit path).
func loginPath(provider string) string {
	if provider == "" || provider == "local" {
		return "/v3-public/localProviders/local"
	}
	return "/v3-public/" + provider + "Providers/" + provider
}

// postForToken POSTs body (optionally with a Bearer token) and returns the
// "token" field (access:secret) from the response.
func postForToken(ctx context.Context, client *http.Client, url, bearer string, body map[string]any) (string, error) {
	buf, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(buf))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var out struct {
		Token   string `json:"token"`
		Message string `json:"message"`
		Code    any    `json:"code"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if out.Message != "" {
			return "", fmt.Errorf("server returned %d: %s", resp.StatusCode, out.Message)
		}
		return "", fmt.Errorf("server returned %d", resp.StatusCode)
	}
	if out.Token == "" {
		return "", fmt.Errorf("no token in response")
	}
	return out.Token, nil
}

// httpClient builds an HTTP client honoring the CA bundle / insecure flag.
func httpClient(caCert string, insecure bool) (*http.Client, error) {
	tlsConf := &tls.Config{MinVersion: tls.VersionTLS12}
	if insecure {
		tlsConf.InsecureSkipVerify = true
	} else if caCert != "" {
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
		tlsConf.RootCAs = pool
	}
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{TLSClientConfig: tlsConf},
	}, nil
}
