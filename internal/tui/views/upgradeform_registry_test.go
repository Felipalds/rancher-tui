package views

import (
	"testing"

	"github.com/Felipalds/rancher-tui/internal/config"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
)

func loadCluster(t *testing.T, prime bool) UpgradeFormModel {
	t.Helper()
	m := NewUpgradeFormModel()
	cl := &config.ClusterConfig{}
	cl.Rancher.Version = "2.15.5"
	cl.Rancher.Prime = prime
	m, _ = m.Update(upgradeClusterLoadedMsg{cluster: cl})
	return m
}

// TestUpgradeForm_PrimeDefaultsFromCluster: the Prime toggle must pre-fill from
// the cluster's stored edition.
func TestUpgradeForm_PrimeDefaultsFromCluster(t *testing.T) {
	assert.True(t, loadCluster(t, true).primeEnabled)
	assert.False(t, loadCluster(t, false).primeEnabled)
}

func TestClusterReplicas(t *testing.T) {
	mk := func(count int, ips int) *config.ClusterConfig {
		c := &config.ClusterConfig{}
		c.Cluster.InstanceCount = count
		for i := 0; i < ips; i++ {
			c.InstanceIPs = append(c.InstanceIPs, "x")
		}
		return c
	}
	assert.Equal(t, 3, clusterReplicas(mk(3, 0)), "uses configured instance count")
	assert.Equal(t, 2, clusterReplicas(mk(0, 2)), "falls back to number of instance IPs")
	assert.Equal(t, 1, clusterReplicas(mk(0, 0)), "falls back to 1")
	assert.Equal(t, 1, clusterReplicas(nil))
}

// TestUpgradeForm_AutofillFromCluster: every field stored on the created cluster
// must be pre-filled in the upgrade form.
func TestUpgradeForm_AutofillFromCluster(t *testing.T) {
	cl := &config.ClusterConfig{}
	cl.Rancher.Version = "2.15.5"
	cl.Rancher.Prime = true
	cl.Rancher.AuditLog = true
	cl.Rancher.AuditLogLevel = 2
	cl.Rancher.ImageTag = "v2.15.5-hotfix.1"
	cl.Rancher.Debug = true
	cl.Cluster.InstanceCount = 3

	m := NewUpgradeFormModel()
	m, _ = m.Update(upgradeClusterLoadedMsg{cluster: cl})

	assert.Equal(t, "2.15.5", m.inputs[0].Value(), "version")
	assert.True(t, m.primeEnabled, "prime")
	assert.Equal(t, "3", m.inputs[3].Value(), "replicas from node count")
	assert.True(t, m.auditLogEnabled, "audit log")
	assert.Equal(t, "2", m.inputs[4].Value(), "audit log level")
	assert.Equal(t, "v2.15.5-hotfix.1", m.inputs[5].Value(), "image tag")
	assert.True(t, m.debugEnabled, "debug")
}

// TestUpgradeForm_PrimeToggle: left/right on the Prime field flips it, enabling a
// community<->prime switch at upgrade time.
func TestUpgradeForm_PrimeToggle(t *testing.T) {
	m := loadCluster(t, false)
	m.focusIndex = 1 // Prime select
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	assert.True(t, m.primeEnabled, "right toggles Prime on")
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	assert.False(t, m.primeEnabled, "left toggles Prime off")
}

// TestUpgradeForm_FocusLayoutConsistent guards the focus renumbering: every focus
// index up to the submit button is either a text input or one of the selects
// (Prime=1, AuditLog=5, Debug=8), with no overlaps, and inputs 0..5 all covered.
func TestUpgradeForm_FocusLayoutConsistent(t *testing.T) {
	selects := map[int]bool{1: true, 5: true, 8: true}
	submit := upgradeMaxFocus // 9

	seenInput := map[int]bool{}
	for fi := 0; fi <= submit; fi++ {
		_, isInput := focusToInput[fi]
		isSelect := selects[fi]
		isSubmit := fi == submit
		// exactly one role per focus index
		count := 0
		for _, b := range []bool{isInput, isSelect, isSubmit} {
			if b {
				count++
			}
		}
		assert.Equalf(t, 1, count, "focus %d must have exactly one role", fi)
		if isInput {
			seenInput[focusToInput[fi]] = true
		}
	}
	for slot := 0; slot <= 5; slot++ {
		assert.Truef(t, seenInput[slot], "input slot %d must be reachable", slot)
	}
}

func TestCanStartUpgrade(t *testing.T) {
	const self = 4321
	tests := []struct {
		name     string
		status   string
		ownerPID int
		want     bool
	}{
		{"running", "running", 0, true},
		{"upgrade-failed", "upgrade-failed", 0, true},
		{"empty", "", 0, true},
		{"created", "created", 0, true},
		{"upgrading in this process is a live lock", "upgrading", self, false},
		{"upgrading owned by an exited process is stale", "upgrading", 9999, true},
		{"upgrading with no recorded owner is stale", "upgrading", 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, canStartUpgrade(tt.status, tt.ownerPID, self))
		})
	}
}

func TestDockerUpgradeImage(t *testing.T) {
	tests := []struct {
		name        string
		customImage string
		prime       bool
		version     string
		imageTag    string
		want        string
	}{
		{"custom overrides", "ghcr.io/x/rancher:t", true, "2.16.1", "", "ghcr.io/x/rancher:t"},
		{"prime <2.16", "", true, "2.15.5", "", "registry.suse.com/rancher/rancher:v2.15.5"},
		{"prime >=2.16 rancher-server", "", true, "2.16.1", "", "registry.rancher.com/rancher/rancher-server:v2.16.1"},
		{"community dockerhub", "", false, "2.16.0", "", "rancher/rancher:v2.16.0"},
		{"community with explicit tag", "", false, "2.15.5", "v2.15.5-hotfix.1", "rancher/rancher:v2.15.5-hotfix.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, dockerUpgradeImage(tt.customImage, tt.prime, tt.version, tt.imageTag))
		})
	}
}
