package upgrade

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Felipalds/rancher-tui/internal/generator"
	"github.com/stretchr/testify/assert"
)

func TestRunner_templateData_RKE2(t *testing.T) {
	runner := NewRunner(UpgradeConfig{
		ClusterName:       "test-cluster",
		Distribution:      "rke2",
		InitIP:            "10.0.0.1",
		SSHPrivateKeyPath: "/tmp/key.pem",
		SSHUser:           "ubuntu",
		Hostname:          "rancher.example.com",
		RancherVersion:    "2.11.7",
		BootstrapPassword: "admin",
		Prime:             true,
		Replicas:          3,
		AuditLog:          true,
		AuditLogLevel:     2,
	})

	data := runner.templateData()

	assert.Equal(t, "10.0.0.1", data.InitIP)
	assert.Equal(t, "ubuntu", data.SSHUser)
	assert.Equal(t, "/tmp/key.pem", data.SSHPrivateKeyPath)
	assert.Equal(t, "rancher.example.com", data.Hostname)
	assert.Equal(t, "2.11.7", data.RancherVersion)
	assert.Equal(t, "admin", data.BootstrapPassword)
	assert.Equal(t, true, data.Prime)
	assert.Equal(t, 3, data.Replicas)
	assert.Equal(t, true, data.AuditLog)
	assert.Equal(t, 2, data.AuditLogLevel)
	assert.Equal(t, "/etc/rancher/rke2/rke2.yaml", data.Kubeconfig)
	assert.Equal(t, "/var/lib/rancher/rke2/bin/kubectl", data.Kubectl)
}

func TestRunner_templateData_K3s(t *testing.T) {
	runner := NewRunner(UpgradeConfig{
		ClusterName:       "k3s-cluster",
		Distribution:      "k3s",
		InitIP:            "10.0.0.2",
		SSHPrivateKeyPath: "/tmp/k3s-key.pem",
		SSHUser:           "ec2-user",
		Hostname:          "rancher.k3s.local",
		RancherVersion:    "2.10.0",
		BootstrapPassword: "secret",
		Prime:             false,
		Replicas:          1,
		AuditLog:          false,
		AuditLogLevel:     0,
	})

	data := runner.templateData()

	assert.Equal(t, "10.0.0.2", data.InitIP)
	assert.Equal(t, "ec2-user", data.SSHUser)
	assert.Equal(t, "rancher.k3s.local", data.Hostname)
	assert.Equal(t, "2.10.0", data.RancherVersion)
	assert.Equal(t, false, data.Prime)
	assert.Equal(t, 1, data.Replicas)
	assert.Equal(t, "/etc/rancher/k3s/k3s.yaml", data.Kubeconfig)
	assert.Equal(t, "/usr/local/bin/k3s kubectl", data.Kubectl)
}

func TestRunner_templateData_DefaultDistributionIsRKE2(t *testing.T) {
	// Non-k3s distribution should use RKE2 paths
	runner := NewRunner(UpgradeConfig{
		Distribution: "rke2",
	})

	data := runner.templateData()

	assert.Equal(t, "/etc/rancher/rke2/rke2.yaml", data.Kubeconfig)
	assert.Equal(t, "/var/lib/rancher/rke2/bin/kubectl", data.Kubectl)
}

func TestRunner_templateData_AllFieldsMapped(t *testing.T) {
	cfg := UpgradeConfig{
		ClusterName:       "full-test",
		Distribution:      "rke2",
		InitIP:            "192.168.1.1",
		SSHPrivateKeyPath: "/keys/id_rsa",
		SSHUser:           "admin",
		Hostname:          "rancher.test",
		RancherVersion:    "2.12.0",
		BootstrapPassword: "p@ss",
		Prime:             true,
		Replicas:          5,
		AuditLog:          true,
		AuditLogLevel:     3,
	}

	runner := NewRunner(cfg)
	data := runner.templateData()

	// Verify every UpgradeConfig field maps to templateData
	assert.Equal(t, cfg.InitIP, data.InitIP)
	assert.Equal(t, cfg.SSHUser, data.SSHUser)
	assert.Equal(t, cfg.SSHPrivateKeyPath, data.SSHPrivateKeyPath)
	assert.Equal(t, cfg.Hostname, data.Hostname)
	assert.Equal(t, cfg.RancherVersion, data.RancherVersion)
	assert.Equal(t, cfg.BootstrapPassword, data.BootstrapPassword)
	assert.Equal(t, cfg.Prime, data.Prime)
	assert.Equal(t, cfg.Replicas, data.Replicas)
	assert.Equal(t, cfg.AuditLog, data.AuditLog)
	assert.Equal(t, cfg.AuditLogLevel, data.AuditLogLevel)
}

func TestSplitImageRef(t *testing.T) {
	tests := []struct {
		name     string
		ref      string
		wantRepo string
		wantTag  string
	}{
		{"repo and tag", "ghcr.io/felipalds/rancher:fix-58320", "ghcr.io/felipalds/rancher", "fix-58320"},
		{"no tag", "ghcr.io/felipalds/rancher", "ghcr.io/felipalds/rancher", ""},
		{"registry with port", "registry:5000/rancher/rancher:v2.15.2", "registry:5000/rancher/rancher", "v2.15.2"},
		{"empty", "", "", ""},
		{"whitespace trimmed", "  ghcr.io/x/rancher:t  ", "ghcr.io/x/rancher", "t"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, tag := splitImageRef(tt.ref)
			assert.Equal(t, tt.wantRepo, repo)
			assert.Equal(t, tt.wantTag, tag)
		})
	}
}

func TestDeriveAgentImage(t *testing.T) {
	tests := []struct {
		name     string
		ref      string
		override string
		want     string
	}{
		{"derive from rancher", "ghcr.io/felipalds/rancher:fix-58320", "", "ghcr.io/felipalds/rancher-agent:fix-58320"},
		{"derive no tag", "ghcr.io/felipalds/rancher", "", "ghcr.io/felipalds/rancher-agent"},
		{"derive from rancher-server (>=2.16)", "registry.rancher.com/rancher/rancher-server:v2.16.1", "", "registry.rancher.com/rancher/rancher-agent:v2.16.1"},
		{"rancher-server no tag", "registry.suse.com/rancher/rancher-server", "", "registry.suse.com/rancher/rancher-agent"},
		{"explicit override wins", "ghcr.io/felipalds/rancher:t", "ghcr.io/other/agent:z", "ghcr.io/other/agent:z"},
		{"non-rancher base suffix", "ghcr.io/x/myimage:t", "", "ghcr.io/x/myimage-agent:t"},
		{"empty ref", "", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, deriveAgentImage(tt.ref, tt.override))
		})
	}
}

func TestTemplateData_CustomImage(t *testing.T) {
	runner := NewRunner(UpgradeConfig{
		Distribution:   "rke2",
		RancherVersion: "2.15.4",
		Prime:          true,
		Replicas:       1,
		CustomImage:    "ghcr.io/felipalds/rancher:fix-58320",
	})
	data := runner.templateData()

	assert.True(t, data.HasCustomImage)
	assert.Equal(t, "ghcr.io/felipalds/rancher", data.CustomImageRepo)
	assert.Equal(t, "fix-58320", data.CustomImageTag)
	assert.Equal(t, "ghcr.io/felipalds/rancher-agent:fix-58320", data.AgentImageRef)
	assert.Equal(t, "rancher-prime/rancher", data.ChartRepo) // chart repo honors Prime
}

func TestTemplateData_NoCustomImage(t *testing.T) {
	runner := NewRunner(UpgradeConfig{Distribution: "rke2", RancherVersion: "2.14.4", Prime: false})
	data := runner.templateData()

	assert.False(t, data.HasCustomImage)
	assert.Empty(t, data.CustomImageRepo)
	assert.Empty(t, data.AgentImageRef)
	assert.Equal(t, "rancher-latest/rancher", data.ChartRepo)
}

func TestUpgradeTemplate_CustomImageRenders(t *testing.T) {
	runner := NewRunner(UpgradeConfig{
		Distribution:   "rke2",
		RancherVersion: "2.15.4",
		Prime:          true,
		Replicas:       1,
		CustomImage:    "ghcr.io/felipalds/rancher:fix-58320",
	})
	out := filepath.Join(t.TempDir(), "upgrade.yml")
	err := generator.NewTemplateRenderer().Render(nil, "templates/upgrade-rancher.yml.tmpl", runner.templateData(), out)
	assert.NoError(t, err)

	b, err := os.ReadFile(out)
	assert.NoError(t, err)
	s := string(b)

	assert.Contains(t, s, "--set rancherImage=ghcr.io/felipalds/rancher")
	assert.Contains(t, s, "--set rancherImageTag=fix-58320")
	assert.Contains(t, s, "--set rancherImagePullPolicy=Always")
	assert.Contains(t, s, "CATTLE_AGENT_IMAGE")
	assert.Contains(t, s, "ghcr.io/felipalds/rancher-agent:fix-58320")
	assert.Contains(t, s, "rancher-prime/rancher")
	// the custom task is gated on, and the stock prime/latest tasks gated off
	assert.Contains(t, s, "when: true") // custom task when: {{.HasCustomImage}}
}

func TestUpgradeTemplate_NoCustomImageUnchanged(t *testing.T) {
	runner := NewRunner(UpgradeConfig{
		Distribution:   "rke2",
		RancherVersion: "2.14.4",
		Prime:          true,
		Replicas:       1,
	})
	out := filepath.Join(t.TempDir(), "upgrade.yml")
	err := generator.NewTemplateRenderer().Render(nil, "templates/upgrade-rancher.yml.tmpl", runner.templateData(), out)
	assert.NoError(t, err)

	b, err := os.ReadFile(out)
	assert.NoError(t, err)
	s := string(b)

	assert.Contains(t, s, "registry.suse.com/rancher/rancher")
	assert.NotContains(t, s, "ghcr.io")
	assert.NotContains(t, s, "CATTLE_AGENT_IMAGE")
}

// renderUpgrade renders the upgrade playbook for cfg and returns its text.
func renderUpgrade(t *testing.T, cfg UpgradeConfig) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "upgrade.yml")
	err := generator.NewTemplateRenderer().Render(nil, "templates/upgrade-rancher.yml.tmpl", NewRunner(cfg).templateData(), out)
	assert.NoError(t, err)
	b, err := os.ReadFile(out)
	assert.NoError(t, err)
	return string(b)
}

// TestUpgradeTemplate_PrimeKeepsSystemDefaultRegistry guards the fix for value
// drift: helm upgrade without --reuse-values drops any value not re-set, so the
// Prime upgrade must re-set systemDefaultRegistry=registry.suse.com (mirroring the
// install) or downstream/agent/system-chart images silently fall back to the
// wrong registry.
func TestUpgradeTemplate_PrimeKeepsSystemDefaultRegistry(t *testing.T) {
	s := renderUpgrade(t, UpgradeConfig{Distribution: "rke2", RancherVersion: "2.15.4", Prime: true, Replicas: 1})
	assert.Contains(t, s, "--set systemDefaultRegistry=registry.suse.com",
		"Prime upgrade must re-set systemDefaultRegistry so it isn't reset to the default registry")
}

// TestUpgradeTemplate_PrimeBelow216 locks today's byte-level behavior for Prime
// <2.16: the legacy rancherImage name and registry.suse.com are both emitted.
func TestUpgradeTemplate_PrimeBelow216(t *testing.T) {
	s := renderUpgrade(t, UpgradeConfig{Distribution: "rke2", RancherVersion: "2.15.5", Prime: true, Replicas: 1})
	assert.Contains(t, s, "--set rancherImage=registry.suse.com/rancher/rancher")
	assert.Contains(t, s, "--set systemDefaultRegistry=registry.suse.com")
}

// TestUpgradeTemplate_PrimeAtLeast216 is the bug fix: for Prime >=2.16 the
// deprecated rancherImage (old "rancher" name) must NOT be set — the chart's
// image.repository selects rancher-server — and the registry must be the open
// Prime location registry.rancher.com.
func TestUpgradeTemplate_PrimeAtLeast216(t *testing.T) {
	s := renderUpgrade(t, UpgradeConfig{Distribution: "rke2", RancherVersion: "2.16.1", Prime: true, Replicas: 1})
	assert.NotContains(t, s, "--set rancherImage=registry.suse.com/rancher/rancher",
		">=2.16 must not force the renamed-away rancher image")
	assert.NotContains(t, s, "--set rancherImage=", ">=2.16 must omit the deprecated rancherImage entirely")
	assert.Contains(t, s, "--set systemDefaultRegistry=registry.rancher.com")
}

// TestUpgradeTemplate_AtomicRollbackAllPaths guards the fix that a failed upgrade
// must roll back instead of leaving Rancher half-upgraded and broken.
func TestUpgradeTemplate_AtomicRollbackAllPaths(t *testing.T) {
	cases := map[string]UpgradeConfig{
		"prime":  {Distribution: "rke2", RancherVersion: "2.15.4", Prime: true, Replicas: 1},
		"latest": {Distribution: "rke2", RancherVersion: "2.15.4", Prime: false, Replicas: 1},
		"custom": {Distribution: "rke2", RancherVersion: "2.15.4", Prime: true, Replicas: 1, CustomImage: "ghcr.io/x/rancher:t"},
	}
	for name, cfg := range cases {
		t.Run(name, func(t *testing.T) {
			s := renderUpgrade(t, cfg)
			assert.Contains(t, s, "--atomic --timeout 10m",
				"every helm upgrade path must be atomic so a failure rolls back")
		})
	}
}

// TestUpgradeTemplate_CattleDebugGatedOnDebug guards the fix that CATTLE_DEBUG is
// no longer forced on for every Prime upgrade — it must appear only when Debug is
// set. The Prime branding env vars must always be present.
func TestUpgradeTemplate_CattleDebugGatedOnDebug(t *testing.T) {
	off := renderUpgrade(t, UpgradeConfig{Distribution: "rke2", RancherVersion: "2.15.4", Prime: true, Replicas: 1, Debug: false})
	assert.NotContains(t, off, "CATTLE_DEBUG", "CATTLE_DEBUG must not be set when Debug is off")
	assert.Contains(t, off, "RANCHER_VERSION_TYPE", "Prime branding env must still be set")
	assert.Contains(t, off, "CATTLE_BASE_UI_BRAND")

	on := renderUpgrade(t, UpgradeConfig{Distribution: "rke2", RancherVersion: "2.15.4", Prime: true, Replicas: 1, Debug: true})
	assert.Contains(t, on, "CATTLE_DEBUG", "CATTLE_DEBUG must be set when Debug is on")
	assert.Contains(t, on, "--debug=true", "helm --debug must be set when Debug is on")
}
