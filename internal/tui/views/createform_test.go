package views

import (
	"strings"
	"testing"

	"github.com/Felipalds/rancher-tui/internal/config"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
)

// filledAWSForm returns a create form with every required AWS field populated and
// OS Image set to Custom (so AMI resolution needs no catalog).
func filledAWSForm() CreateFormModel {
	m := NewCreateFormModel()
	m.missingTools = nil
	m.selectOption(fieldOSImage, "Custom")
	m.syncCustomAMIVisibility()
	m.fields[fieldClusterName].input.SetValue("c1")
	m.fields[fieldSubnetID].input.SetValue("subnet-1")
	m.fields[fieldSecurityGroup].input.SetValue("sg-1")
	m.fields[fieldCustomAMI].input.SetValue("ami-1")
	m.fields[fieldSSHKeyName].input.SetValue("key")
	m.fields[fieldSSHKeyPath].input.SetValue("/k.pem")
	return m
}

func TestValidateCloudRequired(t *testing.T) {
	tests := []struct {
		name                                                      string
		clusterName, subnet, sg, imageProblem, sshKey, sshKeyPath string
		wantContains                                              string
	}{
		{"missing cluster name", "", "s", "g", "", "k", "p", "Cluster name"},
		{"missing subnet", "c", "", "g", "", "k", "p", "Subnet"},
		{"missing security group", "c", "s", "", "", "k", "p", "Security Group"},
		{"image problem is surfaced", "c", "s", "g", "Custom AMI ID is required", "k", "p", "Custom AMI ID"},
		{"missing ssh key name", "c", "s", "g", "", "", "p", "SSH Key Name"},
		{"missing ssh key path", "c", "s", "g", "", "k", "", "SSH Private Key Path"},
		{"all present", "c", "s", "g", "", "k", "p", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := validateCloudRequired(tt.clusterName, tt.subnet, tt.sg, tt.imageProblem, tt.sshKey, tt.sshKeyPath)
			if tt.wantContains == "" {
				assert.Empty(t, got)
			} else {
				assert.Contains(t, got, tt.wantContains)
			}
		})
	}
}

func TestCreateForm_SelectedImage(t *testing.T) {
	t.Run("known distro resolves without an AMI", func(t *testing.T) {
		m := NewCreateFormModel()
		m.selectOption(fieldOSImage, "Ubuntu 22.04 LTS")
		distro, ami, problem := m.selectedImage()
		assert.Equal(t, "Ubuntu 22.04 LTS", distro)
		assert.Empty(t, ami)
		assert.Empty(t, problem)
	})
	t.Run("custom with no AMI is a problem", func(t *testing.T) {
		m := NewCreateFormModel()
		m.selectOption(fieldOSImage, "Custom")
		m.fields[fieldCustomAMI].input.SetValue("")
		distro, ami, problem := m.selectedImage()
		assert.Empty(t, distro)
		assert.Empty(t, ami)
		assert.NotEmpty(t, problem)
	})
	t.Run("custom with an AMI is used", func(t *testing.T) {
		m := NewCreateFormModel()
		m.selectOption(fieldOSImage, "Custom")
		m.fields[fieldCustomAMI].input.SetValue("ami-abc")
		distro, ami, problem := m.selectedImage()
		assert.Empty(t, distro)
		assert.Equal(t, "ami-abc", ami)
		assert.Empty(t, problem)
	})
}

func TestDefaultSSHUser(t *testing.T) {
	assert.Equal(t, "admin", defaultSSHUser("admin", "RHEL 9"), "explicit user wins")
	assert.Equal(t, "ec2-user", defaultSSHUser("", "RHEL 9"), "falls back to distro user")
	assert.Equal(t, "ubuntu", defaultSSHUser("", "Unknown OS"), "falls back to ubuntu")
}

func TestCreateForm_HandleLocalSubmitFeedback(t *testing.T) {
	t.Run("empty cluster name surfaces a message", func(t *testing.T) {
		m := filledAWSForm()
		m.fields[fieldClusterName].input.SetValue("")
		m2, _ := m.handleLocalSubmit(false)
		assert.Contains(t, m2.statusMsg, "Cluster name")
	})
	t.Run("missing AMI surfaces a message", func(t *testing.T) {
		m := filledAWSForm()
		m.fields[fieldCustomAMI].input.SetValue("")
		m2, _ := m.handleLocalSubmit(false)
		assert.NotEmpty(t, m2.statusMsg)
	})
	t.Run("fully valid form clears the status and submits", func(t *testing.T) {
		m := filledAWSForm()
		m2, cmd := m.handleLocalSubmit(false)
		assert.Empty(t, m2.statusMsg)
		assert.NotNil(t, cmd, "a valid submit returns a create command")
	})
}

func TestCreateForm_CtrlPNoProfilesFeedback(t *testing.T) {
	m := NewCreateFormModel()
	m.profiles = &config.ProfilesConfig{Profiles: map[string]*config.Profile{}}
	m2, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	assert.Contains(t, m2.statusMsg, "No saved profiles")
	assert.False(t, m2.showProfileSelect)
}

func TestCreateForm_CtrlSRequiresClusterName(t *testing.T) {
	m := NewCreateFormModel() // default provider is AWS
	m.fields[fieldClusterName].input.SetValue("")
	m2, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	assert.Contains(t, m2.statusMsg, "cluster name")
}

func TestCreateForm_ProfileFromForm(t *testing.T) {
	m := filledAWSForm()
	m.fields[fieldRegion].input.SetValue("us-west-2")
	m.fields[fieldInstanceType].input.SetValue("t3.large")
	m.fields[fieldSSHUser].input.SetValue("ec2-user")

	p := m.profileFromForm()
	assert.Equal(t, "us-west-2", p.Region)
	assert.Equal(t, "subnet-1", p.SubnetID)
	assert.Equal(t, "sg-1", p.SecurityGroupID)
	assert.Equal(t, "ami-1", p.AMI)
	assert.Equal(t, "t3.large", p.InstanceType)
	assert.Equal(t, "key", p.SSHKeyName)
	assert.Equal(t, "/k.pem", p.SSHPrivateKeyPath)
	assert.Equal(t, "ec2-user", p.SSHUser)
}

func TestCreateForm_SaveProfileWritesFile(t *testing.T) {
	t.Chdir(t.TempDir())

	m := filledAWSForm()
	msg := m.saveProfile("myprofile", m.profileFromForm())()

	saved, ok := msg.(profileSavedMsg)
	assert.True(t, ok, "expected profileSavedMsg")
	assert.NoError(t, saved.err)
	assert.Equal(t, "myprofile", saved.name)

	loaded, err := config.LoadProfiles("profiles.yaml")
	assert.NoError(t, err)
	assert.True(t, loaded.HasProfiles())
	got, err := loaded.GetProfile("myprofile")
	assert.NoError(t, err)
	assert.Equal(t, "ami-1", got.AMI)
}

// providerOptionIndex returns the index of the first provider option containing
// the given substring, or -1 if none matches.
func providerOptionIndex(m *CreateFormModel, substr string) int {
	for i, opt := range m.fields[fieldProvider].options {
		if strings.Contains(opt, substr) {
			return i
		}
	}
	return -1
}

func TestCreateForm_CNIVisibility(t *testing.T) {
	tests := []struct {
		name     string
		distro   string
		docker   bool
		provider string
		wantShow bool
	}{
		{"RKE2 on AWS shows CNI", "RKE2", false, "AWS", true},
		{"K3s hides CNI", "K3s", false, "AWS", false},
		{"Docker install hides CNI", "RKE2", true, "AWS", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := NewCreateFormModel()
			m.selectOption(fieldK8sDistro, tt.distro)
			if tt.docker {
				m.selectOption(fieldInstallMethod, "Docker")
			}
			m.fields[fieldProvider].selected = providerOptionIndex(&m, tt.provider)
			m.syncProviderVisibility()

			assert.Equal(t, !tt.wantShow, m.fields[fieldCNI].hidden)
		})
	}
}

func TestCreateForm_CNIReachesClusterConfig(t *testing.T) {
	m := filledAWSForm()
	m.selectOption(fieldCNI, "calico")

	p, problem := m.collectCloudParams()
	assert.Empty(t, problem)
	assert.Equal(t, "calico", p.cni)

	cfg := p.toClusterConfig("", "")
	assert.Equal(t, "calico", cfg.Kubernetes.Config["cni"])
}

func TestCreateForm_CNIIgnoredForK3s(t *testing.T) {
	m := filledAWSForm()
	m.selectOption(fieldK8sDistro, "K3s")
	m.selectOption(fieldCNI, "calico")

	p, problem := m.collectCloudParams()
	assert.Empty(t, problem)
	assert.Empty(t, p.cni)

	cfg := p.toClusterConfig("", "")
	_, ok := cfg.Kubernetes.Config["cni"]
	assert.False(t, ok, "K3s must not carry a CNI key")
}

func TestCreateForm_ProfileCarriesCNI(t *testing.T) {
	m := filledAWSForm()
	m.selectOption(fieldCNI, "cilium")
	assert.Equal(t, "cilium", m.profileFromForm().CNI)

	m.selectOption(fieldCNI, "canal")
	m.profiles = &config.ProfilesConfig{Profiles: make(map[string]*config.Profile)}
	m.profiles.AddProfile("cilium-profile", &config.Profile{CNI: "cilium"})
	m.loadProfileIntoForm("cilium-profile")
	assert.Equal(t, "cilium", m.fields[fieldCNI].options[m.fields[fieldCNI].selected])
}

func TestCreateForm_LoadProfileWithoutCNIResetsToCanal(t *testing.T) {
	m := filledAWSForm()
	m.profiles = &config.ProfilesConfig{Profiles: make(map[string]*config.Profile)}
	m.profiles.AddProfile("cilium-profile", &config.Profile{CNI: "cilium"})
	m.profiles.AddProfile("legacy-profile", &config.Profile{Region: "us-east-1"})

	m.loadProfileIntoForm("cilium-profile")
	m.loadProfileIntoForm("legacy-profile")

	assert.Equal(t, "canal", m.fields[fieldCNI].options[m.fields[fieldCNI].selected])
}
