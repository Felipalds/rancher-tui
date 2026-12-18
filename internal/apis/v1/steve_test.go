package v1

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Felipalds/rancher-tui/internal/apis/transport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTestClient wires a Client to an httptest server and records the last request.
func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return New(&transport.Doer{BaseURL: srv.URL, Token: "t", HTTP: srv.Client()})
}

func TestListLocalCluster(t *testing.T) {
	var gotPath, gotQuery string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.Path, r.URL.RawQuery
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type": "collection", "resourceType": "pod", "revision": "107440",
			"data": []map[string]any{
				{"id": "cattle-system/rancher-0", "type": "pod", "metadata": map[string]any{"name": "rancher-0", "namespace": "cattle-system"}},
				{"id": "cattle-system/rancher-1", "type": "pod", "metadata": map[string]any{"name": "rancher-1", "namespace": "cattle-system"}},
			},
		})
	})

	col, err := c.List(context.Background(), "local", TypePod, transport.ListOptions{Filters: []string{"metadata.namespace=cattle-system"}})
	require.NoError(t, err)
	assert.Equal(t, "/v1/pod", gotPath)
	assert.Equal(t, "filter=metadata.namespace%3Dcattle-system", gotQuery)
	assert.Equal(t, "107440", col.Revision)
	require.Len(t, col.Data, 2)
	assert.Equal(t, "rancher-0", col.Data[0].Metadata.Name)
	assert.Equal(t, "cattle-system", col.Data[0].Metadata.Namespace)
}

func TestListDownstreamUsesClusterProxy(t *testing.T) {
	var gotPath string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewEncoder(w).Encode(map[string]any{"type": "collection", "data": []any{}})
	})
	_, err := c.List(context.Background(), "c-m-abcde", TypePod, transport.ListOptions{})
	require.NoError(t, err)
	assert.Equal(t, "/k8s/clusters/c-m-abcde/v1/pod", gotPath)
}

func TestGetNamespacedDecodesSpec(t *testing.T) {
	var gotPath string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "ns1/s1", "type": "secret",
			"metadata": map[string]any{"name": "s1", "namespace": "ns1", "state": map[string]any{"name": "active"}},
			"data":     map[string]any{"key": "dmFsdWU="},
		})
	})

	res, err := c.Get(context.Background(), "local", TypeSecret, "ns1", "s1")
	require.NoError(t, err)
	assert.Equal(t, "/v1/secret/ns1/s1", gotPath)
	assert.Equal(t, "s1", res.Metadata.Name)
	require.NotNil(t, res.Metadata.State)
	assert.Equal(t, "active", res.Metadata.State.Name)

	var full struct {
		Data map[string]string `json:"data"`
	}
	require.NoError(t, res.Into(&full))
	assert.Equal(t, "dmFsdWU=", full.Data["key"])
}

func TestCreatePostsToCollection(t *testing.T) {
	var gotMethod, gotPath string
	var gotBody map[string]any
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "ns1/s1", "metadata": map[string]any{"name": "s1"}})
	})

	res, err := c.Create(context.Background(), "local", TypeSecret, map[string]any{"metadata": map[string]any{"name": "s1"}})
	require.NoError(t, err)
	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/v1/secret", gotPath)
	assert.Equal(t, "s1", res.Metadata.Name)
}

func TestUpdatePutsToResource(t *testing.T) {
	var gotMethod, gotPath string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		_ = json.NewEncoder(w).Encode(map[string]any{"metadata": map[string]any{"name": "s1"}})
	})
	_, err := c.Update(context.Background(), "local", TypeSecret, "ns1", "s1", map[string]any{"x": 1})
	require.NoError(t, err)
	assert.Equal(t, http.MethodPut, gotMethod)
	assert.Equal(t, "/v1/secret/ns1/s1", gotPath)
}

func TestDeleteNamespaced(t *testing.T) {
	var gotMethod, gotPath string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		w.WriteHeader(http.StatusOK)
	})
	require.NoError(t, c.Delete(context.Background(), "local", TypePod, "ns1", "p1"))
	assert.Equal(t, http.MethodDelete, gotMethod)
	assert.Equal(t, "/v1/pod/ns1/p1", gotPath)
}

func TestDeleteClusterScoped(t *testing.T) {
	var gotPath string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	})
	require.NoError(t, c.Delete(context.Background(), "local", TypeNamespace, "", "ns1"))
	assert.Equal(t, "/v1/namespace/ns1", gotPath)
}
