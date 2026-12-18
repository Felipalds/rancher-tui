package v3

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Felipalds/rancher-tui/internal/apis/transport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return New(&transport.Doer{BaseURL: srv.URL, Token: "t", HTTP: srv.Client()})
}

func TestListClusters(t *testing.T) {
	var gotPath string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type": "collection",
			"data": []map[string]any{
				{"id": "local", "type": "cluster", "name": "local"},
				{"id": "c-m-abcde", "type": "cluster", "name": "prod"},
			},
		})
	})

	col, err := c.List(context.Background(), TypeCluster, transport.ListOptions{})
	require.NoError(t, err)
	assert.Equal(t, "/v3/cluster", gotPath)
	require.Len(t, col.Data, 2)
	assert.Equal(t, "local", col.Data[0].Name)
	assert.Equal(t, "c-m-abcde", col.Data[1].ID)
}

func TestGetClusterDecodesRaw(t *testing.T) {
	var gotPath string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": "c-m-abcde", "type": "cluster", "name": "prod", "state": "active",
		})
	})

	res, err := c.Get(context.Background(), TypeCluster, "c-m-abcde")
	require.NoError(t, err)
	assert.Equal(t, "/v3/cluster/c-m-abcde", gotPath)
	assert.Equal(t, "prod", res.Name)

	var full struct {
		State string `json:"state"`
	}
	require.NoError(t, res.Into(&full))
	assert.Equal(t, "active", full.State)
}

func TestCreateCloudCredential(t *testing.T) {
	var gotMethod, gotPath string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "cc-xyz", "name": "aws-cred"})
	})

	res, err := c.Create(context.Background(), TypeCloudCredential, map[string]any{"name": "aws-cred"})
	require.NoError(t, err)
	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/v3/cloudCredential", gotPath)
	assert.Equal(t, "cc-xyz", res.ID)
}

func TestActionAddsQueryParam(t *testing.T) {
	var gotMethod, gotPath, gotQuery string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotQuery = r.Method, r.URL.Path, r.URL.RawQuery
		_ = json.NewEncoder(w).Encode(map[string]any{"config": "kubeconfig-yaml"})
	})

	res, err := c.Action(context.Background(), TypeCluster, "c-m-abcde", "generateKubeconfig", nil)
	require.NoError(t, err)
	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/v3/cluster/c-m-abcde", gotPath)
	assert.Equal(t, "action=generateKubeconfig", gotQuery)
	var full struct {
		Config string `json:"config"`
	}
	require.NoError(t, res.Into(&full))
	assert.Equal(t, "kubeconfig-yaml", full.Config)
}

func TestDelete(t *testing.T) {
	var gotMethod, gotPath string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	})
	require.NoError(t, c.Delete(context.Background(), TypeToken, "t-1"))
	assert.Equal(t, http.MethodDelete, gotMethod)
	assert.Equal(t, "/v3/token/t-1", gotPath)
}
