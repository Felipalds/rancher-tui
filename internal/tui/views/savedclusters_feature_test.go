package views

import (
	"testing"

	"github.com/Felipalds/rancher-tui/internal/config"
	"github.com/stretchr/testify/assert"
)

// TestDashboardHasSavedClustersItem guards the new main-menu entry.
func TestDashboardHasSavedClustersItem(t *testing.T) {
	var found bool
	for _, it := range defaultDashItems() {
		if it.label == "Saved Clusters" {
			found = true
			assert.Equal(t, StateSavedClustersList, it.target)
		}
	}
	assert.True(t, found, "dashboard menu must include a Saved Clusters entry")
}

// TestCreateForm_ThreeButtonNavigation verifies focus cycles through all three
// buttons: fields → [Apply] → [Apply & Save] → [Save] → back to a field, reverse too.
func TestCreateForm_ThreeButtonNavigation(t *testing.T) {
	m := filledAWSForm()
	n := len(m.fields)
	applyIdx, applySaveIdx, saveIdx := n, n+1, n+2

	// Forward: [Apply] -> [Apply & Save] -> [Save] -> first visible field.
	assert.Equal(t, applySaveIdx, m.nextVisibleFieldOrApply(applyIdx))
	assert.Equal(t, saveIdx, m.nextVisibleFieldOrApply(applySaveIdx))
	wrapped := m.nextVisibleFieldOrApply(saveIdx)
	assert.Less(t, wrapped, n, "after the last button, focus returns to a field")
	assert.False(t, m.fields[wrapped].hidden, "wrapped-to field must be visible")

	// Backward: [Save] -> [Apply & Save] -> [Apply] -> last visible field.
	assert.Equal(t, applySaveIdx, m.prevVisibleFieldOrApply(saveIdx))
	assert.Equal(t, applyIdx, m.prevVisibleFieldOrApply(applySaveIdx))
	back := m.prevVisibleFieldOrApply(applyIdx)
	assert.Less(t, back, n, "before [Apply] is a field")
	assert.False(t, m.fields[back].hidden)
}

// TestHandleSubmitSave_AWSOnly ensures Apply & Save rejects non-AWS paths with a
// clear message rather than silently saving something that can't be redeployed.
func TestHandleSubmitSave_AWSOnly(t *testing.T) {
	m := filledAWSForm()
	// Force the Docker install method so the path is non-AWS-cluster.
	m.selectOption(fieldInstallMethod, "Docker")
	m.syncInstallMethodVisibility()

	m2, cmd := m.handleSubmitSave()
	assert.Nil(t, cmd, "non-AWS Apply & Save must not start work")
	assert.Contains(t, m2.statusMsg, "AWS")
}

// TestLoadSavedClusterIntoForm verifies a saved cluster prefills the form fields,
// including the referenced credential once the credential list is present.
func TestLoadSavedClusterIntoForm(t *testing.T) {
	m := NewCreateFormModel()
	// Simulate the credential list having loaded.
	m.fields[fieldCredentials].options = []string{"other", "my-aws"}

	sc := &config.SavedCluster{
		Name:           "prod",
		CredentialName: "my-aws",
		Config: &config.ClusterConfig{
			Provider: config.ProviderSection{Type: "aws", Config: map[string]interface{}{
				"region": "eu-west-1", "subnet_id": "subnet-abc",
				"security_group_id": "sg-xyz", "instance_type": "t3.large",
				// Custom AMI: a real config leaves distro empty and sets ami.
				"distro": "", "ami": "ami-123",
			}},
			Kubernetes: config.KubernetesSection{Distribution: "rke2", Config: map[string]interface{}{"version": "v1.33.7+rke2r1"}},
			Rancher:    config.RancherSection{Deploy: true, Version: "2.11.7", BootstrapPassword: "s3cret"},
			SSH:        config.SSHSection{KeyName: "k", PrivateKeyPath: "/k.pem", User: "ubuntu"},
			Cluster:    config.ClusterSection{NodePrefix: "np", InstanceCount: 5},
		},
	}
	m.pendingEdit = sc
	m.loadSavedClusterIntoForm(sc)

	assert.Equal(t, "prod", m.fields[fieldClusterName].input.Value())
	assert.Equal(t, "eu-west-1", m.fields[fieldRegion].input.Value())
	assert.Equal(t, "subnet-abc", m.fields[fieldSubnetID].input.Value())
	assert.Equal(t, "sg-xyz", m.fields[fieldSecurityGroup].input.Value())
	assert.Equal(t, "t3.large", m.fields[fieldInstanceType].input.Value())
	assert.Equal(t, "5", m.fields[fieldInstanceCount].input.Value())
	assert.Equal(t, "s3cret", m.fields[fieldBootstrapPwd].input.Value())
	// Custom AMI path selected.
	assert.Equal(t, "ami-123", m.fields[fieldCustomAMI].input.Value())
	// Credential restored to the referenced one (index 1).
	assert.Equal(t, 1, m.fields[fieldCredentials].selected)

	// Round-trip back out: collected params carry the edited values.
	p, problem := m.collectCloudParams()
	assert.Empty(t, problem)
	assert.Equal(t, "prod", p.name)
	assert.Equal(t, "my-aws", p.credential)
	assert.Equal(t, 5, p.instanceCount)
}
