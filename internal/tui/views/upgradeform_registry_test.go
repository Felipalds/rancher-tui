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
	tests := []struct {
		status string
		want   bool
	}{
		{"running", true},
		{"upgrade-failed", true},
		{"", true},
		{"created", true},
		{"upgrading", false},
	}
	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			assert.Equal(t, tt.want, canStartUpgrade(tt.status))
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
