package docker

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDockerConfig_PrimeImage(t *testing.T) {
	tests := []struct {
		name     string
		version  string
		imageTag string
		want     string
	}{
		{"2.15.5 -> suse/rancher", "2.15.5", "", "registry.suse.com/rancher/rancher:v2.15.5"},
		{"2.16.1 -> rancher.com/rancher-server", "2.16.1", "", "registry.rancher.com/rancher/rancher-server:v2.16.1"},
		{"explicit tag <2.16", "2.15.5", "v2.15.5-hotfix-abc.1", "registry.suse.com/rancher/rancher:v2.15.5-hotfix-abc.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &DockerRancherConfig{RancherVersion: tt.version, ImageTag: tt.imageTag}
			assert.Equal(t, tt.want, c.PrimeImage())
		})
	}
}

func renderPlaybook(t *testing.T, cfg map[string]interface{}) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(filepath.Join("..", "..", ".."))
	require.NoError(t, NewOrchestrator().GeneratePlaybook(context.Background(), cfg, dir))
	b, err := os.ReadFile(filepath.Join(dir, "site.yml"))
	require.NoError(t, err)
	return string(b)
}

func TestDockerInstall_PrimeBelow216(t *testing.T) {
	s := renderPlaybook(t, map[string]interface{}{"rancher_version": "2.15.5", "rancher_prime": true})
	assert.Contains(t, s, `rancher_prime_image: "registry.suse.com/rancher/rancher:v2.15.5"`)
	assert.Contains(t, s, "{{ rancher_prime_image }}")
	assert.NotContains(t, s, "registry.suse.com/rancher/rancher:{% if rancher_image_tag")
}

func TestDockerInstall_PrimeAtLeast216(t *testing.T) {
	s := renderPlaybook(t, map[string]interface{}{"rancher_version": "2.16.1", "rancher_prime": true})
	assert.Contains(t, s, `rancher_prime_image: "registry.rancher.com/rancher/rancher-server:v2.16.1"`)
}
