package views

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const clusterLocalObjectJSON = `{
  "apiVersion": "management.cattle.io/v3",
  "kind": "Cluster",
  "metadata": { "name": "local" },
  "spec": { "displayName": "local" },
  "status": {
    "version": { "gitVersion": "v1.31.5+k3s1" },
    "conditions": [{ "type": "Ready", "status": "True" }]
  }
}`

// a get-by-name may return the object, or a single-item list; both must parse.
const clusterLocalListJSON = `[` + clusterLocalObjectJSON + `]`

const cattlePodsJSON = `[
  { "metadata": { "name": "rancher-webhook-1", "namespace": "cattle-system" },
    "status": { "phase": "Running", "containerStatuses": [{ "ready": true }] } },
  { "metadata": { "name": "rancher-2", "namespace": "cattle-system" },
    "status": { "phase": "Pending", "containerStatuses": [{ "ready": false }, { "ready": true }] } }
]`

func TestParseClusterSummary(t *testing.T) {
	for _, in := range []string{clusterLocalObjectJSON, clusterLocalListJSON} {
		s := parseClusterSummary([]byte(in))
		assert.Equal(t, "local", s.ID)
		assert.Equal(t, "local", s.DisplayName)
		assert.Equal(t, "v1.31.5+k3s1", s.Version)
		assert.Equal(t, "True", s.Ready)
	}
}

func TestParsePods(t *testing.T) {
	pods := parsePods([]byte(cattlePodsJSON))
	require.Len(t, pods, 2)
	assert.Equal(t, "rancher-webhook-1", pods[0].Name)
	assert.Equal(t, "Running", pods[0].Phase)
	assert.Equal(t, "1/1", pods[0].Ready)
	assert.Equal(t, "Pending", pods[1].Phase)
	assert.Equal(t, "1/2", pods[1].Ready)
}

func TestClusterDetailLoadPopulates(t *testing.T) {
	var m ClusterDetailModel
	m.server = "dev"
	m, _ = m.Update(clusterDetailLoadedMsg{
		summary: clusterSummary{ID: "local", DisplayName: "local", Version: "v1.31.5+k3s1", Ready: "True"},
		pods:    []podRow{{Name: "a", Ready: "1/1", Phase: "Running"}, {Name: "b", Ready: "0/1", Phase: "Pending"}},
	})
	assert.True(t, m.loaded)
	require.Len(t, m.pods, 2)

	// j/k navigates the pod list.
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	assert.Equal(t, 1, m.cursor)
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")})
	assert.Equal(t, 0, m.cursor)
}

func TestClusterDetailReservedKeysComingSoon(t *testing.T) {
	var m ClusterDetailModel
	m, _ = m.Update(clusterDetailLoadedMsg{})
	for _, k := range []string{"l", "s", "f"} {
		m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
		assert.Contains(t, m.status, "soon", "%s should be reserved as coming soon", k)
	}
}
