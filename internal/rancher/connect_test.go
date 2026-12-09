package rancher

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeRancher serves the two endpoints HeadlessToken uses: the public local
// login and the /v3/token mint. It records what it received.
type fakeRancher struct {
	loginBody map[string]any
	mintAuth  string
	mintBody  map[string]any
}

func newFakeRancher(t *testing.T) (*fakeRancher, *httptest.Server) {
	t.Helper()
	fr := &fakeRancher{}
	mux := http.NewServeMux()
	mux.HandleFunc("/v3-public/localProviders/local", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&fr.loginBody)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"type":"token","token":"token-sess:sessionsecret"}`))
	})
	mux.HandleFunc("/v3/token", func(w http.ResponseWriter, r *http.Request) {
		fr.mintAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&fr.mintBody)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"type":"token","token":"token-key:apisecret"}`))
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return fr, srv
}

func TestHeadlessTokenHappyPath(t *testing.T) {
	fr, srv := newFakeRancher(t)
	key, err := HeadlessToken(context.Background(), ConnectOptions{
		URL:      srv.URL,
		Username: "admin",
		Password: "bootstrap-pw",
	})
	require.NoError(t, err)
	assert.Equal(t, "token-key:apisecret", key, "returns the minted API key, not the session token")

	assert.Equal(t, "admin", fr.loginBody["username"])
	assert.Equal(t, "bootstrap-pw", fr.loginBody["password"])
	assert.Equal(t, "token", fr.loginBody["responseType"])
	assert.Equal(t, "Bearer token-sess:sessionsecret", fr.mintAuth, "mint must use the session token")
}

func TestHeadlessTokenDefaultsUsernameToAdmin(t *testing.T) {
	fr, srv := newFakeRancher(t)
	_, err := HeadlessToken(context.Background(), ConnectOptions{URL: srv.URL, Password: "pw"})
	require.NoError(t, err)
	assert.Equal(t, "admin", fr.loginBody["username"])
}

func TestHeadlessTokenLoginFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"type":"error","code":"Unauthorized","message":"invalid credentials"}`))
	}))
	t.Cleanup(srv.Close)
	_, err := HeadlessToken(context.Background(), ConnectOptions{URL: srv.URL, Password: "wrong"})
	require.Error(t, err)
}

func TestHeadlessTokenRequiresPassword(t *testing.T) {
	_, err := HeadlessToken(context.Background(), ConnectOptions{URL: "https://x", Password: ""})
	require.Error(t, err)
}

func TestHeadlessTokenTLSInsecure(t *testing.T) {
	fr, srv := newFakeRancherTLS(t)
	_ = fr
	// Default (verify on) against a self-signed server fails.
	_, err := HeadlessToken(context.Background(), ConnectOptions{URL: srv.URL, Password: "pw"})
	require.Error(t, err, "self-signed cert must fail without insecure/CA")

	// Insecure accepts it.
	key, err := HeadlessToken(context.Background(), ConnectOptions{URL: srv.URL, Password: "pw", Insecure: true})
	require.NoError(t, err)
	assert.Equal(t, "token-key:apisecret", key)
}

func newFakeRancherTLS(t *testing.T) (*fakeRancher, *httptest.Server) {
	t.Helper()
	fr := &fakeRancher{}
	mux := http.NewServeMux()
	mux.HandleFunc("/v3-public/localProviders/local", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"token":"token-sess:sessionsecret"}`))
	})
	mux.HandleFunc("/v3/token", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"token":"token-key:apisecret"}`))
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	return fr, srv
}
