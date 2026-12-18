package views

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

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
