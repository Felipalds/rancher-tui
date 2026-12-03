package rke2

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestAddons_WaitsForIngressWebhook guards the fix for the Rancher install race:
// the RKE2 ingress-nginx admission webhook must be waited on before Rancher is
// installed.
func TestAddons_WaitsForIngressWebhook(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("templates", "addons.yml.tmpl"))
	assert.NoError(t, err)
	content := string(raw)

	assert.Contains(t, content, "rke2-ingress-nginx-controller-admission",
		"must wait for the ingress-nginx admission webhook before installing Rancher")
}

// TestAddons_RancherInstallGatedOnRollout guards the fix for the rancher-webhook
// race: once Rancher boots it registers a secrets-mutating webhook, and until the
// rancher-webhook pod is Ready every secret write (including Helm's own release
// secret) is rejected. Re-running helm in an `until` loop therefore fails against
// a webhook that isn't up yet and turns a good install into a hard failure. So
// helm must run ONCE without failing the play on a webhook timeout, and success
// must instead be gated on the rancher-webhook and rancher deployment rollouts.
func TestAddons_RancherInstallGatedOnRollout(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("templates", "addons.yml.tmpl"))
	assert.NoError(t, err)
	content := string(raw)

	// The helm install must NOT retry in an until loop (that is the bug).
	assert.NotContains(t, content, "until: rancher_prime_install.rc == 0",
		"helm install must not retry against the not-yet-ready rancher-webhook")
	assert.NotContains(t, content, "until: rancher_latest_install.rc == 0")

	// A webhook timeout on the install must not fail the play.
	assert.Contains(t, content, "failed_when: false",
		"a webhook timeout on the helm install must not fail the deploy")

	// Success is gated on the Rancher deployment rolling out.
	assert.Contains(t, content, "rollout status deploy/rancher ",
		"must gate success on the Rancher deployment rolling out")
	assert.Contains(t, content, "until: rancher_rollout.rc == 0",
		"the Rancher rollout wait is the authoritative success gate")

	// rancher-webhook is created by Rancher AFTER its own pod is healthy, so its
	// wait must come AFTER the Rancher rollout and must be best-effort — never the
	// hard gate (that was the previous bug: it failed while Rancher was fine).
	rancherIdx := strings.Index(content, "rollout status deploy/rancher ")
	webhookIdx := strings.Index(content, "rollout status deploy/rancher-webhook")
	assert.NotEqual(t, -1, rancherIdx)
	assert.NotEqual(t, -1, webhookIdx)
	assert.Less(t, rancherIdx, webhookIdx,
		"the Rancher rollout gate must come before the best-effort webhook wait")
	// The webhook wait must carry failed_when: false after it.
	assert.Contains(t, content[webhookIdx:], "failed_when: false",
		"the rancher-webhook wait must be best-effort, not a hard failure")

	// Final gate: the deploy must wait until the dashboard actually answers HTTP,
	// so "deployment complete" never means a 504-ing dashboard.
	assert.Contains(t, content, `until: rancher_ping.stdout == "200"`,
		"must wait for the Rancher dashboard to return HTTP 200 before declaring success")
}

// TestAddons_IngressAppArmorUnconfined guards the fix for strict-AppArmor hosts
// (e.g. recent Ubuntu/kernels) where the confined ingress-nginx controller
// cannot signal its nginx workers ("kill() ... Permission denied"), crash-loops,
// and never exposes admission endpoints — blocking the Rancher install. The
// controller must be patched to run AppArmor-unconfined and its crash-looped
// pods replaced, BEFORE the admission-endpoint wait.
func TestAddons_IngressAppArmorUnconfined(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("templates", "addons.yml.tmpl"))
	assert.NoError(t, err)
	content := string(raw)

	assert.Contains(t, content, "appArmorProfile",
		"must set an AppArmor profile on the ingress-nginx controller")
	assert.Contains(t, content, "Unconfined",
		"the ingress-nginx controller must run AppArmor-unconfined")

	// The unconfined patch must come before we wait on the admission endpoints,
	// otherwise the controller is still crash-looping when the wait runs.
	patchIdx := strings.Index(content, "appArmorProfile")
	waitIdx := strings.Index(content, "Wait for ingress-nginx admission webhook endpoints")
	assert.NotEqual(t, -1, patchIdx)
	assert.NotEqual(t, -1, waitIdx)
	assert.Less(t, patchIdx, waitIdx,
		"AppArmor patch must be applied before waiting for admission endpoints")
}
