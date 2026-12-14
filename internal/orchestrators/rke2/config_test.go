package rke2

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRKE2Config_FromMap_Defaults(t *testing.T) {
	cfg := &RKE2Config{}
	cfg.FromMap(map[string]interface{}{})

	assert.Equal(t, defaultVersion, cfg.RKE2Version)
	assert.Equal(t, defaultRancherVersion, cfg.RancherVersion)
	assert.Equal(t, defaultBootstrapPassword, cfg.BootstrapPassword)
	assert.True(t, cfg.DeployRancher)
}

func TestRKE2Config_FromMap_VersionKey(t *testing.T) {
	cfg := &RKE2Config{}
	cfg.FromMap(map[string]interface{}{"rke2_version": "v1.32.6+rke2r1"})

	assert.Equal(t, "v1.32.6+rke2r1", cfg.RKE2Version)
}

// The create form used to store the Kubernetes version under the generic
// "version" key, so every deployment fell back to the default version.
func TestRKE2Config_FromMap_LegacyVersionKey(t *testing.T) {
	cfg := &RKE2Config{}
	cfg.FromMap(map[string]interface{}{"version": "v1.32.6+rke2r1"})

	assert.Equal(t, "v1.32.6+rke2r1", cfg.RKE2Version)
}

func TestRKE2Config_FromMap_CanonicalKeyWins(t *testing.T) {
	cfg := &RKE2Config{}
	cfg.FromMap(map[string]interface{}{
		"rke2_version": "v1.32.6+rke2r1",
		"version":      "v1.35.0+rke2r1",
	})

	assert.Equal(t, "v1.32.6+rke2r1", cfg.RKE2Version)
}

func TestRKE2Config_FromMap_EmptyVersionFallsBackToDefault(t *testing.T) {
	cfg := &RKE2Config{}
	cfg.FromMap(map[string]interface{}{"rke2_version": ""})

	assert.Equal(t, defaultVersion, cfg.RKE2Version)
}

func TestRKE2Config_FromMap_CNI(t *testing.T) {
	tests := []struct {
		name string
		in   map[string]interface{}
		want string
	}{
		{"unset defaults to canal", map[string]interface{}{}, "canal"},
		{"empty defaults to canal", map[string]interface{}{"cni": ""}, "canal"},
		{"calico is honoured", map[string]interface{}{"cni": "calico"}, "calico"},
		{"cilium is honoured", map[string]interface{}{"cni": "cilium"}, "cilium"},
		{"flannel is honoured", map[string]interface{}{"cni": "flannel"}, "flannel"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &RKE2Config{}
			cfg.FromMap(tt.in)
			assert.Equal(t, tt.want, cfg.CNI)
		})
	}
}

func TestOrchestrator_ValidateCNI(t *testing.T) {
	tests := []struct {
		name    string
		cni     interface{}
		wantErr bool
	}{
		{"missing is fine", nil, false},
		{"canal", "canal", false},
		{"calico", "calico", false},
		{"cilium", "cilium", false},
		{"flannel", "flannel", false},
		{"unknown plugin rejected", "weave", true},
		{"case must match RKE2 key", "Calico", true},
		{"non-string rejected instead of defaulting to canal", []string{"cilium"}, true},
		{"number rejected", 5, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := map[string]interface{}{}
			if tt.cni != nil {
				cfg["cni"] = tt.cni
			}
			err := NewOrchestrator().Validate(cfg)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// The CNI is chosen at install time: the init node must write it to
// config.yaml before rke2-server starts, and joining nodes must agree.
func TestTemplates_WriteCNIConfig(t *testing.T) {
	init := readTemplate(t, "init.yml.tmpl")
	join := readTemplate(t, "join.yml.tmpl")
	playbook := readTemplate(t, "playbook.yml.tmpl")

	assert.Contains(t, playbook, `rke2_cni: "{{.CNI}}"`, "init and join plays must receive the CNI")
	assert.Equal(t, 2, strings.Count(playbook, `rke2_cni: "{{.CNI}}"`))

	writeIdx := strings.Index(init, "cni: {{ rke2_cni }}")
	startIdx := strings.Index(init, "Enable and start RKE2 Server")
	assert.NotEqual(t, -1, writeIdx, "init must write cni into config.yaml")
	assert.Less(t, writeIdx, startIdx, "cni must be written before rke2-server starts")

	assert.Contains(t, join, "cni: {{ rke2_cni }}", "join config must carry the same CNI")
}

// A retry must not rewrite the CNI of a node that already has one: RKE2 keeps
// the running CNI, so the mismatch has to fail before config.yaml is written.
func TestTemplates_RejectCNIChangeOnInitializedNode(t *testing.T) {
	for _, tmpl := range []struct{ file, write string }{
		{"init.yml.tmpl", "Write RKE2 config (CNI)"},
		{"join.yml.tmpl", "Create RKE2 config file for joining"},
	} {
		content := readTemplate(t, tmpl.file)
		checkIdx := strings.Index(content, "Refuse to change the CNI of an existing node")
		writeIdx := strings.Index(content, tmpl.write)
		assert.NotEqual(t, -1, checkIdx, "%s must refuse CNI changes", tmpl.file)
		assert.NotEqual(t, -1, writeIdx, "%s must still write config.yaml", tmpl.file)
		assert.Less(t, checkIdx, writeIdx, "%s must check the CNI before writing config.yaml", tmpl.file)
	}
}

// A node initialized before the cni key existed has no cni line. Its CNI is
// canal, so the guard must still detect a different request on it.
func TestTemplates_GuardDetectsNodesWithoutCNIKey(t *testing.T) {
	for _, file := range []string{"init.yml.tmpl", "join.yml.tmpl"} {
		content := readTemplate(t, file)
		assert.Contains(t, content, "/var/lib/rancher/rke2/server/db", "%s must recognise an initialized server", file)
		assert.Contains(t, content, "/var/lib/rancher/rke2/agent", "%s must recognise an initialized agent", file)
		assert.Contains(t, content, ":-canal}", "%s must treat a missing cni key as canal", file)
	}
}

// A failed first attempt can leave config.yaml with a CNI on a node that never
// initialized. The guard must only compare CNIs once RKE2 state exists.
func TestTemplates_CNIGuardChecksInitializedStateFirst(t *testing.T) {
	for _, file := range []string{"init.yml.tmpl", "join.yml.tmpl"} {
		content := readTemplate(t, file)
		stateIdx := strings.Index(content, "/var/lib/rancher/rke2/server/db")
		cmpIdx := strings.Index(content, "sed -n 's/^cni: *//p'")
		assert.NotEqual(t, -1, cmpIdx, "%s must read the CNI from config.yaml", file)
		assert.NotEqual(t, -1, stateIdx, "%s must check for RKE2 state", file)
		assert.Less(t, stateIdx, cmpIdx, "%s must check RKE2 state before comparing CNIs", file)
	}
}

// init rewrote config.yaml as a whole, dropping any other RKE2 setting on a
// retry with the same CNI. Only the cni line may change.
func TestTemplates_InitUpdatesOnlyCNILine(t *testing.T) {
	content := readTemplate(t, "init.yml.tmpl")
	assert.Contains(t, content, "lineinfile")
	assert.Contains(t, content, "regexp: '^cni:'")
	assert.NotContains(t, content, "      cni: {{ rke2_cni }}\n    mode: '0600'")
}

func TestRKE2Config_FromMap_NodeCount(t *testing.T) {
	tests := []struct {
		name string
		in   map[string]interface{}
		want int
	}{
		{"missing is zero", map[string]interface{}{}, 0},
		{"int is honoured", map[string]interface{}{"instance_count": 1}, 1},
		{"float from JSON is honoured", map[string]interface{}{"instance_count": float64(3)}, 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &RKE2Config{}
			cfg.FromMap(tt.in)
			assert.Equal(t, tt.want, cfg.NodeCount)
		})
	}
}

// Cilium's operator defaults to 2 replicas with hostNetwork on port 9234, so a
// single-node cluster cannot schedule the second one. The init node writes a
// HelmChartConfig limiting it to one replica before rke2-server starts.
func TestTemplates_CiliumSingleNodeOperator(t *testing.T) {
	init := readTemplate(t, "init.yml.tmpl")
	playbook := readTemplate(t, "playbook.yml.tmpl")

	assert.Equal(t, 1, strings.Count(playbook, "rke2_node_count: {{.NodeCount}}"), "init play must receive the node count")

	manifest := "/var/lib/rancher/rke2/server/manifests/rke2-cilium-config.yaml"
	assert.Contains(t, init, manifest)
	assert.Contains(t, init, "kind: HelmChartConfig")
	assert.Contains(t, init, "name: rke2-cilium\n")
	assert.Contains(t, init, "replicas: 1")
	assert.Contains(t, init, "rke2_cni == 'cilium' and rke2_node_count | int == 1")

	writeIdx := strings.Index(init, manifest)
	startIdx := strings.Index(init, "Enable and start RKE2 Server")
	assert.NotEqual(t, -1, writeIdx)
	assert.Less(t, writeIdx, startIdx, "HelmChartConfig must exist before rke2-server starts")
}

func readTemplate(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("templates", name))
	assert.NoError(t, err)
	return string(raw)
}

func TestGetRequiredFields_VersionDefaults(t *testing.T) {
	defaults := map[string]interface{}{}
	for _, field := range GetRequiredFields() {
		defaults[field.Name] = field.Default
	}

	assert.Equal(t, defaultVersion, defaults["rke2_version"])
	assert.Equal(t, defaultRancherVersion, defaults["rancher_version"])
}

func TestGetDefaultConfig(t *testing.T) {
	got := GetDefaultConfig()

	assert.Equal(t, defaultVersion, got["rke2_version"])
	assert.Equal(t, defaultRancherVersion, got["rancher_version"])
}
