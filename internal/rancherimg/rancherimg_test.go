package rancherimg

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAtLeast(t *testing.T) {
	tests := []struct {
		name         string
		version      string
		major, minor int
		want         bool
	}{
		{"2.15.5 >= 2.16", "2.15.5", 2, 16, false},
		{"2.16.0 >= 2.16", "2.16.0", 2, 16, true},
		{"2.16.1 >= 2.16", "2.16.1", 2, 16, true},
		{"2.14.4 >= 2.16", "2.14.4", 2, 16, false},
		{"v-prefixed 2.16.1", "v2.16.1", 2, 16, true},
		{"rc suffix", "2.16.0-rc1", 2, 16, true},
		{"head suffix", "2.16.1-ced9b19-head", 2, 16, true},
		{"hotfix suffix on 2.15", "2.15.5-hotfix-abc.1", 2, 16, false},
		{"major only bump", "3.0.0", 2, 16, true},
		{"minor equal boundary", "2.16", 2, 16, true},
		{"minor below boundary no patch", "2.15", 2, 16, false},
		{"empty -> false (conservative)", "", 2, 16, false},
		{"garbage -> false (conservative)", "latest", 2, 16, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, AtLeast(tt.version, tt.major, tt.minor))
		})
	}
}

func TestPrimeHelmImage(t *testing.T) {
	tests := []struct {
		name         string
		version      string
		wantImage    string
		wantRegistry string
	}{
		{"2.15.5 keeps suse (byte-identical)", "2.15.5", "registry.suse.com/rancher/rancher", "registry.suse.com"},
		{"2.14.4 keeps suse", "2.14.4", "registry.suse.com/rancher/rancher", "registry.suse.com"},
		{"2.16.1 omits rancherImage, uses rancher.com", "2.16.1", "", "registry.rancher.com"},
		{"2.16.0 omits rancherImage, uses rancher.com", "2.16.0", "", "registry.rancher.com"},
		{"head build >=2.16", "2.16.1-ced9b19-head", "", "registry.rancher.com"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			img, reg := PrimeHelmImage(tt.version)
			assert.Equal(t, tt.wantImage, img)
			assert.Equal(t, tt.wantRegistry, reg)
		})
	}
}

func TestPrimeDockerImage(t *testing.T) {
	tests := []struct {
		name     string
		version  string
		imageTag string
		want     string
	}{
		{"2.15.5 default tag", "2.15.5", "", "registry.suse.com/rancher/rancher:v2.15.5"},
		{"2.16.1 default tag -> rancher-server", "2.16.1", "", "registry.rancher.com/rancher/rancher-server:v2.16.1"},
		{"explicit tag <2.16", "2.15.5", "v2.15.5-hotfix-abc.1", "registry.suse.com/rancher/rancher:v2.15.5-hotfix-abc.1"},
		{"explicit tag >=2.16", "2.16.1", "v2.16.1-ced9b19-head", "registry.rancher.com/rancher/rancher-server:v2.16.1-ced9b19-head"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, PrimeDockerImage(tt.version, tt.imageTag))
		})
	}
}
