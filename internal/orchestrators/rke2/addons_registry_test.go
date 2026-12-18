package rke2

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRKE2Config_PrimeImageRegistry(t *testing.T) {
	tests := []struct {
		name         string
		version      string
		wantImage    string
		wantRegistry string
	}{
		{"2.15.5 keeps suse", "2.15.5", "registry.suse.com/rancher/rancher", "registry.suse.com"},
		{"2.14.4 keeps suse", "2.14.4", "registry.suse.com/rancher/rancher", "registry.suse.com"},
		{"2.16.1 omits image, rancher.com", "2.16.1", "", "registry.rancher.com"},
		{"2.16.0 omits image, rancher.com", "2.16.0", "", "registry.rancher.com"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &RKE2Config{RancherVersion: tt.version}
			assert.Equal(t, tt.wantImage, c.PrimeRancherImage())
			assert.Equal(t, tt.wantRegistry, c.PrimeRegistry())
		})
	}
}

// renderSite renders site.yml for the given config map and returns its text.
// GeneratePlaybook reads templates via a repo-root-relative path, so the test
// runs from the repo root (t.Chdir restores the cwd at test end).
func renderSite(t *testing.T, cfg map[string]interface{}) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(filepath.Join("..", "..", ".."))
	err := NewOrchestrator().GeneratePlaybook(context.Background(), cfg, dir)
	require.NoError(t, err)
	b, err := os.ReadFile(filepath.Join(dir, "site.yml"))
	require.NoError(t, err)
	return string(b)
}

// TestAddons_PrimeBelow216_UnchangedRegistry locks today's behavior for Prime
// <2.16: the legacy image name and registry.suse.com are wired through.
func TestAddons_PrimeBelow216_UnchangedRegistry(t *testing.T) {
	s := renderSite(t, map[string]interface{}{
		"rancher_version": "2.15.5", "rancher_prime": true, "deploy_rancher": true,
		"instance_count": 1,
	})
	assert.Contains(t, s, `rancher_image: "registry.suse.com/rancher/rancher"`)
	assert.Contains(t, s, `rancher_registry: "registry.suse.com"`)
	// addons consumes the vars (Jinja resolved by Ansible at runtime)
	assert.Contains(t, s, "{% if rancher_image %}--set rancherImage={{ rancher_image }}{% endif %}")
	assert.Contains(t, s, "--set systemDefaultRegistry={{ rancher_registry }}")
	// the old hardcoded name must be gone
	assert.NotContains(t, s, "--set rancherImage=registry.suse.com/rancher/rancher")
}

// TestAddons_PrimeAtLeast216_OpenRegistry is the bug fix for install: >=2.16 must
// not pin the renamed-away image and must target the open Prime registry.
func TestAddons_PrimeAtLeast216_OpenRegistry(t *testing.T) {
	s := renderSite(t, map[string]interface{}{
		"rancher_version": "2.16.1", "rancher_prime": true, "deploy_rancher": true,
		"instance_count": 1,
	})
	assert.Contains(t, s, `rancher_image: ""`, ">=2.16 must leave rancher_image empty so the chart picks rancher-server")
	assert.Contains(t, s, `rancher_registry: "registry.rancher.com"`)
}

// TestAddons_NoRancher_NoRancherTasks guards the pure rke2 case: deploy=false must
// not emit the Rancher deploy play at all.
func TestAddons_NoRancher_NoRancherTasks(t *testing.T) {
	s := renderSite(t, map[string]interface{}{
		"rancher_version": "2.16.1", "deploy_rancher": false, "instance_count": 1,
	})
	assert.NotContains(t, s, "Deploy Rancher Management Server")
	assert.NotContains(t, s, "rancher-prime/rancher")
}
