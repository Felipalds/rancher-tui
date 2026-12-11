package views

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const downstreamClustersJSON = `[
  { "metadata": { "name": "local" }, "spec": { "displayName": "local" },
    "status": { "version": { "gitVersion": "v1.31.5+k3s1" },
                "conditions": [{ "type": "Ready", "status": "True" }] } },
  { "metadata": { "name": "c-m-abc123" }, "spec": { "displayName": "edge-1" },
    "status": { "version": { "gitVersion": "v1.30.4+rke2r1" },
                "conditions": [{ "type": "Ready", "status": "False" }] } }
]`

func TestParseDownstream(t *testing.T) {
	rows := parseDownstream([]byte(downstreamClustersJSON))
	require.Len(t, rows, 2)
	assert.Equal(t, "local", rows[0].Name)
	assert.Equal(t, "True", rows[0].Ready)
	assert.Equal(t, "v1.31.5+k3s1", rows[0].Version)
	assert.Equal(t, "edge-1", rows[1].Name, "uses displayName over id")
	assert.Equal(t, "False", rows[1].Ready)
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
		info: clusterInfo{Name: "aws-prod", URL: "https://r.example.com", Status: "running", Distro: "rke2", Nodes: 3, RancherDeployed: true},
		downstream: []downstreamRow{
			{Name: "local", Ready: "True", Version: "v1.31.5+k3s1"},
			{Name: "edge-1", Ready: "False", Version: "v1.30.4+rke2r1"},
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
	m, _ = m.Update(clusterDetailLoadedMsg{info: clusterInfo{Name: "aws-prod"}})
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	assert.NotNil(t, cmd, "r should trigger a reload command")
}
