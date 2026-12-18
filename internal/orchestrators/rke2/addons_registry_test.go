package rke2

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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

// The Prime install must NOT pin the image name or registry: the Helm chart
// already encodes the right image.repository (rancher vs rancher-server) and
// defaults systemDefaultRegistry per version, so forcing them only breaks things
// (e.g. hardcoding registry.suse.com for a 2.16 cluster whose image moved to
// registry.rancher.com). The deployer stays faithful to the chart for every
// version.
func assertNoForcedImageOrRegistry(t *testing.T, s string) {
	t.Helper()
	assert.NotContains(t, s, "--set systemDefaultRegistry",
		"deployer must not force systemDefaultRegistry; let the chart default")
	assert.NotContains(t, s, "--set rancherImage=",
		"deployer must not force rancherImage; let the chart's image.repository decide")
	// The old version-forced ansible vars must be gone.
	assert.NotContains(t, s, "rancher_image:")
	assert.NotContains(t, s, "rancher_registry:")
}

func TestAddons_PrimeBelow216_NoForcedRegistry(t *testing.T) {
	s := renderSite(t, map[string]interface{}{
		"rancher_version": "2.15.5", "rancher_prime": true, "deploy_rancher": true,
		"instance_count": 1,
	})
	assert.Contains(t, s, "rancher-prime/rancher")
	assertNoForcedImageOrRegistry(t, s)
}

func TestAddons_PrimeAtLeast216_NoForcedRegistry(t *testing.T) {
	s := renderSite(t, map[string]interface{}{
		"rancher_version": "2.16.1", "rancher_prime": true, "deploy_rancher": true,
		"instance_count": 1,
	})
	assert.Contains(t, s, "rancher-prime/rancher")
	assertNoForcedImageOrRegistry(t, s)
}

// The opt-in image tag override (hotfix builds) must still flow through.
func TestAddons_ImageTagStillFlows(t *testing.T) {
	s := renderSite(t, map[string]interface{}{
		"rancher_version": "2.16.1", "rancher_prime": true, "deploy_rancher": true,
		"rancher_image_tag": "v2.16.1-ced9b19-head", "instance_count": 1,
	})
	assert.Contains(t, s, `rancher_image_tag: "v2.16.1-ced9b19-head"`)
	assert.Contains(t, s, "{% if rancher_image_tag %}--set rancherImageTag={{ rancher_image_tag }}{% endif %}")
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
