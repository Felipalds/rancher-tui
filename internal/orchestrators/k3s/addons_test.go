package k3s

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestAddons_RancherInstallGatedOnRollout guards the fix for the rancher-webhook
// race (see the RKE2 test of the same name for the full rationale): once Rancher
// boots it registers a secrets-mutating webhook, and re-running helm in an `until`
// loop fails against that not-yet-ready webhook and turns a good install into a
// hard failure. So helm must run ONCE without failing the play on a webhook
// timeout, and success must be gated on the rancher-webhook and rancher rollouts.
func TestAddons_RancherInstallGatedOnRollout(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("templates", "addons.yml.tmpl"))
	assert.NoError(t, err)
	content := string(raw)

	assert.NotContains(t, content, "until: rancher_prime_install.rc == 0",
		"helm install must not retry against the not-yet-ready rancher-webhook")
	assert.NotContains(t, content, "until: rancher_latest_install.rc == 0")

	assert.Contains(t, content, "failed_when: false",
		"a webhook timeout on the helm install must not fail the deploy")

	assert.Contains(t, content, "rollout status deploy/rancher ",
		"must gate success on the Rancher deployment rolling out")
	assert.Contains(t, content, "until: rancher_rollout.rc == 0",
		"the Rancher rollout wait is the authoritative success gate")

	// rancher-webhook is created by Rancher AFTER its own pod is healthy, so its
	// wait must come AFTER the Rancher rollout and must be best-effort.
	rancherIdx := strings.Index(content, "rollout status deploy/rancher ")
	webhookIdx := strings.Index(content, "rollout status deploy/rancher-webhook")
	assert.NotEqual(t, -1, rancherIdx)
	assert.NotEqual(t, -1, webhookIdx)
	assert.Less(t, rancherIdx, webhookIdx,
		"the Rancher rollout gate must come before the best-effort webhook wait")
	assert.Contains(t, content[webhookIdx:], "failed_when: false",
		"the rancher-webhook wait must be best-effort, not a hard failure")

	// Final gate: the deploy must wait until the dashboard actually answers HTTP.
	assert.Contains(t, content, `until: rancher_ping.stdout == "200"`,
		"must wait for the Rancher dashboard to return HTTP 200 before declaring success")
}
