// Package transport is the single place in rancher-tui that talks to net/http.
// It provides Doer, a thin JSON HTTP client scoped to one Rancher server (base
// URL + bearer token + a TLS-configured *http.Client), plus reusable helpers for
// list query parameters, typed API errors and TLS setup. The v1 (Steve) and v3
// (Norman) API packages are built entirely on top of it, so no other package
// constructs HTTP requests.
package transport

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Doer performs JSON HTTP requests against one Rancher server. The connection
// manager holds one Doer per connected Rancher; concurrent use is safe because a
// Doer carries no mutable state (the underlying *http.Client is concurrency-safe).
type Doer struct {
	BaseURL string       // e.g. https://rancher.example.com (no trailing slash required)
	Token   string       // access:secret API key, sent as a Bearer token; empty omits auth
	HTTP    *http.Client // TLS-configured client; nil falls back to http.DefaultClient
	TLS     *tls.Config  // same TLS settings as HTTP, for the websocket dialer (watch); may be nil
}

// Get issues GET path?query and decodes a JSON body into out (out may be nil).
func (d *Doer) Get(ctx context.Context, path string, query url.Values, out any) error {
	return d.do(ctx, http.MethodGet, path, query, nil, out)
}

// Post issues POST path with body as JSON and decodes the response into out.
func (d *Doer) Post(ctx context.Context, path string, body, out any) error {
	return d.do(ctx, http.MethodPost, path, nil, body, out)
}

// Put issues PUT path with body as JSON and decodes the response into out.
func (d *Doer) Put(ctx context.Context, path string, body, out any) error {
	return d.do(ctx, http.MethodPut, path, nil, body, out)
}

// Delete issues DELETE path and decodes the response into out (out may be nil).
func (d *Doer) Delete(ctx context.Context, path string, out any) error {
	return d.do(ctx, http.MethodDelete, path, nil, nil, out)
}

// URL joins the base URL, path and query into an absolute request URL. Exported
// so the watch layer can build the same URL for a websocket dial.
func (d *Doer) URL(path string, query url.Values) string {
	full := strings.TrimRight(d.BaseURL, "/") + "/" + strings.TrimLeft(path, "/")
	if len(query) > 0 {
		full += "?" + query.Encode()
	}
	return full
}

func (d *Doer) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	var reqBody io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encoding request body: %w", err)
		}
		reqBody = bytes.NewReader(buf)
	}

	req, err := http.NewRequestWithContext(ctx, method, d.URL(path, query), reqBody)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if d.Token != "" {
		req.Header.Set("Authorization", "Bearer "+d.Token)
	}

	client := d.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("reading response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return parseAPIError(resp.StatusCode, respBody)
	}
	if out != nil && len(respBody) > 0 {
		if err := json.Unmarshal(respBody, out); err != nil {
			return fmt.Errorf("decoding response: %w", err)
		}
	}
	return nil
}
