package views

import (
	"encoding/json"
	"testing"

	v1 "github.com/Felipalds/rancher-tui/internal/apis/v1"
	apiv3 "github.com/Felipalds/rancher-tui/internal/apis/v3"
	"github.com/Felipalds/rancher-tui/internal/rancher"
	"github.com/Felipalds/rancher-tui/internal/rancher/store"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Norman /v3/cluster shape: fields at the root (name/state/version).
const downstreamClustersJSON = `{"type":"collection","data":[
  {"id":"local","type":"cluster","name":"local","state":"active","version":{"gitVersion":"v1.31.5+k3s1"}},
  {"id":"c-m-abc123","type":"cluster","name":"edge-1","state":"error","version":{"gitVersion":"v1.30.4+rke2r1"}}
]}`

func TestParseDownstreamV3(t *testing.T) {
	var col apiv3.Collection
	require.NoError(t, json.Unmarshal([]byte(downstreamClustersJSON), &col))

	rows := parseDownstreamV3(&col)
	require.Len(t, rows, 2)
	assert.Equal(t, "local", rows[0].ID)
	assert.Equal(t, "local", rows[0].Name)
	assert.Equal(t, "active", rows[0].Ready)
	assert.Equal(t, "v1.31.5+k3s1", rows[0].Version)
	assert.Equal(t, "c-m-abc123", rows[1].ID)
	assert.Equal(t, "edge-1", rows[1].Name)
	assert.Equal(t, "error", rows[1].Ready)
}

func TestParseDownstreamV3Nil(t *testing.T) {
	assert.Nil(t, parseDownstreamV3(nil))
}

func TestWrapCursor(t *testing.T) {
	assert.Equal(t, 0, wrapNext(0, 0))
	assert.Equal(t, 1, wrapNext(0, 3))
	assert.Equal(t, 0, wrapNext(2, 3))
	assert.Equal(t, 2, wrapPrev(0, 3))
}

func TestClusterDetailLoadPopulatesAndNavigates(t *testing.T) {
	var m ClusterDetailModel
	m.cluster = "aws-prod"
	m, _ = m.Update(clusterDetailLoadedMsg{
		info:   clusterInfo{Name: "aws-prod", URL: "https://r.example.com", Status: "running", Distro: "rke2", Nodes: 3, RancherDeployed: true},
		server: "aws-prod",
		downstream: []downstreamRow{
			{ID: "local", Name: "local", Ready: "active", Version: "v1.31.5+k3s1"},
			{ID: "c-m-abc123", Name: "edge-1", Ready: "error", Version: "v1.30.4+rke2r1"},
		},
	})
	assert.True(t, m.loaded)
	require.Len(t, m.downstream, 2)

	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	assert.Equal(t, 1, m.cursor)
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")})
	assert.Equal(t, 0, m.cursor)
}

func TestClusterDetailSurfacesNote(t *testing.T) {
	var m ClusterDetailModel
	m, _ = m.Update(clusterDetailLoadedMsg{
		info: clusterInfo{Name: "x"},
		note: "Rancher is not deployed on this cluster",
	})
	assert.Contains(t, m.status, "not deployed")
}

func TestClusterDetailRefreshReloads(t *testing.T) {
	var m ClusterDetailModel
	m.cluster = "aws-prod"
	m, _ = m.Update(clusterDetailLoadedMsg{info: clusterInfo{Name: "aws-prod"}, server: "aws-prod"})
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	assert.NotNil(t, cmd, "r should trigger a reload command")
}

func TestRefreshPodsFromStore(t *testing.T) {
	st := store.New()
	svc := rancher.NewService(nil, st)
	m := ClusterDetailModel{svc: svc, server: "prod", podTarget: "local"}

	key := store.Key{Server: "prod", Cluster: "local", Type: v1.TypePod}
	st.Apply(key, v1.Event{Type: v1.EventCreate, Resource: v1.Resource{
		ID:       "cattle-system/rancher-0",
		Metadata: v1.Metadata{Name: "rancher-0", Namespace: "cattle-system", State: &v1.State{Name: "running"}},
	}})

	m.refreshPods()
	require.Len(t, m.pods, 1)
	assert.Equal(t, "rancher-0", m.pods[0].Name)
	assert.Equal(t, "cattle-system", m.pods[0].Namespace)
	assert.Equal(t, "running", m.pods[0].Status)
}

func TestPodsChangedReissuesWait(t *testing.T) {
	st := store.New()
	svc := rancher.NewService(nil, st)
	m := ClusterDetailModel{svc: svc, server: "prod", podTarget: "local"}
	_, cmd := m.Update(podsChangedMsg{})
	assert.NotNil(t, cmd, "podsChangedMsg should re-arm the change listener")
}
