package transport

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type payload struct {
	Name string `json:"name"`
}

func TestDoerGet(t *testing.T) {
	var gotAuth, gotAccept, gotPath, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotAccept = r.Header.Get("Accept")
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		_ = json.NewEncoder(w).Encode(payload{Name: "pod-a"})
	}))
	defer srv.Close()

	d := &Doer{BaseURL: srv.URL, Token: "access:secret", HTTP: srv.Client()}
	var out payload
	err := d.Get(context.Background(), "/v1/pods", url.Values{"filter": {"metadata.namespace=x"}}, &out)

	require.NoError(t, err)
	assert.Equal(t, "pod-a", out.Name)
	assert.Equal(t, "Bearer access:secret", gotAuth)
	assert.Equal(t, "application/json", gotAccept)
	assert.Equal(t, "/v1/pods", gotPath)
	assert.Equal(t, "filter=metadata.namespace%3Dx", gotQuery)
}

func TestDoerPostSendsBodyAndContentType(t *testing.T) {
	var gotCT string
	var gotBody payload
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCT = r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(payload{Name: "created"})
	}))
	defer srv.Close()

	d := &Doer{BaseURL: srv.URL, Token: "t", HTTP: srv.Client()}
	var out payload
	err := d.Post(context.Background(), "/v1/secrets", payload{Name: "sec"}, &out)

	require.NoError(t, err)
	assert.Equal(t, "application/json", gotCT)
	assert.Equal(t, "sec", gotBody.Name)
	assert.Equal(t, "created", out.Name)
}

func TestDoerPutAndDelete(t *testing.T) {
	var methods []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	d := &Doer{BaseURL: srv.URL, HTTP: srv.Client()}
	require.NoError(t, d.Put(context.Background(), "/v1/secrets/x", payload{Name: "y"}, nil))
	require.NoError(t, d.Delete(context.Background(), "/v1/secrets/x", nil))
	assert.Equal(t, []string{http.MethodPut, http.MethodDelete}, methods)
}

func TestDoerMapsErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type": "error", "status": 404, "code": "NotFound", "message": "pods not found",
		})
	}))
	defer srv.Close()

	d := &Doer{BaseURL: srv.URL, HTTP: srv.Client()}
	err := d.Get(context.Background(), "/v1/pods", nil, nil)

	require.Error(t, err)
	assert.True(t, IsNotFound(err), "should classify as not found")
	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, 404, apiErr.Status)
	assert.Equal(t, "NotFound", apiErr.Code)
	assert.Equal(t, "pods not found", apiErr.Message)
}

func TestDoerErrorFallsBackToRawBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("upstream down"))
	}))
	defer srv.Close()

	d := &Doer{BaseURL: srv.URL, HTTP: srv.Client()}
	err := d.Get(context.Background(), "/v1/pods", nil, nil)

	require.Error(t, err)
	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, 502, apiErr.Status)
	assert.Equal(t, "upstream down", apiErr.Message)
}

func TestDoerNoTokenOmitsAuthHeader(t *testing.T) {
	hadAuth := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, hadAuth = r.Header["Authorization"]
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	d := &Doer{BaseURL: srv.URL, HTTP: srv.Client()}
	require.NoError(t, d.Get(context.Background(), "/ping", nil, nil))
	assert.False(t, hadAuth, "no token should mean no Authorization header")
}
