package views

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Felipalds/rancher-tui/internal/config"
	"github.com/Felipalds/rancher-tui/internal/core"
	"github.com/Felipalds/rancher-tui/internal/credentials"
	"github.com/Felipalds/rancher-tui/internal/orchestrators/rke2"
	"github.com/Felipalds/rancher-tui/internal/preflight"
	"github.com/Felipalds/rancher-tui/internal/providers/aws"
	"github.com/Felipalds/rancher-tui/internal/workflow"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// FieldType represents the type of form field
type FieldType int

const (
	FieldText FieldType = iota
	FieldSelect
)

// FormField represents a single form field
type FormField struct {
	fieldType   FieldType
	label       string
	input       textinput.Model
	options     []string // For select fields
	selected    int      // Selected option index
	placeholder string
	hidden      bool
}

// Field indices — kept as constants so the rest of the file stays in sync.
const (
	fieldInstallMethod  = 0
	fieldProvider       = 1
	fieldCredentials    = 2
	fieldK8sDistro      = 3
	fieldClusterName    = 4
	fieldNodePrefix     = 5
	fieldRegion         = 6
	fieldSubnetID       = 7
	fieldSecurityGroup  = 8
	fieldOSImage        = 9
	fieldCustomAMI      = 10
	fieldInstanceType   = 11
	fieldInstanceCount  = 12
	fieldSSHKeyName     = 13
	fieldSSHKeyPath     = 14
	fieldSSHUser        = 15
	fieldK8sVersion     = 16
	fieldCNI            = 17 // RKE2-only: CNI plugin chosen at install time
	fieldDeployRancher  = 18
	fieldRancherPrime   = 19
	fieldRancherVersion = 20
	fieldBootstrapPwd   = 21
	fieldImageTag       = 22
	fieldDebugMode      = 23
	fieldHostPort       = 24 // Docker-only: custom HTTPS port

	// Harvester/Vagrant local-install fields (appended so existing indices stay
	// stable). Shown only on the Vagrant + Harvester path.
	fieldHvPassword  = 25
	fieldHvToken     = 26
	fieldHvVIP       = 27
	fieldHvVIPMode   = 28
	fieldHvNodeCPU   = 29
	fieldHvNodeMem   = 30
	fieldHvNodeDisk  = 31
	fieldHvSubnet    = 32
	fieldHvNTP       = 33
	fieldHvMgmtIface = 34
	fieldHvISOPath   = 35
	fieldHvFirmware  = 36
)

// harvesterOnlyFields are shown only on the local Harvester (libvirt) path.
// fieldHvPXEIP is intentionally omitted — there is no PXE server in the
// ISO-install flow.
var harvesterOnlyFields = []int{
	fieldHvPassword, fieldHvToken, fieldHvVIP, fieldHvVIPMode,
	fieldHvNodeCPU, fieldHvNodeMem, fieldHvNodeDisk,
	fieldHvSubnet, fieldHvNTP, fieldHvMgmtIface, fieldHvFirmware, fieldHvISOPath,
}

// requiredCloudFields marks the fields that must be filled before an AWS/cloud
// cluster can be created. The View renders a red "*" next to each. Cluster name
// is required in every mode; the rest are hidden (and thus unmarked) on the
// local Harvester path. fieldCustomAMI is only visible when OS Image is Custom.
var requiredCloudFields = map[int]bool{
	fieldClusterName:   true,
	fieldSubnetID:      true,
	fieldSecurityGroup: true,
	fieldCustomAMI:     true,
	fieldSSHKeyName:    true,
	fieldSSHKeyPath:    true,
}

// CreateFormModel represents the simplified cluster creation form
type CreateFormModel struct {
	width  int
	height int

	// Form fields
	fields      []FormField
	focusIndex  int
	credentials *credentials.CloudCredentials
	profiles    *config.ProfilesConfig
	amis        *config.AMIsConfig

	// Scroll state for tall forms
	scrollOffset       int
	showProfileSelect  bool
	profileSelectIndex int

	// statusMsg surfaces inline notices (e.g. not-yet-implemented selections)
	statusMsg string

	// Harvester version picker (local-VM path): available = releases from GitHub,
	// cached = versions with an ISO already downloaded under harvester-isos/.
	harvesterAvailable []string
	harvesterCached    []string

	// awsOSOptions holds the AMI distro options (+"Custom") once loaded, so the
	// shared OS Image field can be restored after leaving the Vagrant path.
	awsOSOptions []string

	// missingTools lists the external CLIs (tofu, ansible-playbook) not found in
	// PATH, resolved once at construction. When non-empty the cloud (AWS) Apply
	// path is blocked, since the deploy would fail when it shells out to them.
	missingTools []preflight.Tool

	// editingSavedName is the original saved-cluster name when the form was opened
	// to edit one ("" for a fresh create). On Save/Apply&Save a changed name moves
	// the entry (rename). pendingEdit holds the loaded saved cluster so the async
	// credential list can re-apply its selection once it arrives.
	editingSavedName string
	pendingEdit      *config.SavedCluster
}

// NewCreateFormModel creates a new simplified creation form
func NewCreateFormModel() CreateFormModel {
	m := CreateFormModel{
		width:        80,
		height:       20,
		focusIndex:   0,
		scrollOffset: 0,
		missingTools: preflight.MissingTools(),
	}

	m.initFields()

	return m
}

// Init initializes the form
func (m CreateFormModel) Init() tea.Cmd {
	return tea.Batch(
		textinput.Blink,
		m.loadCredentials(),
		m.loadProfiles(),
		m.loadAMIsForForm(),
		loadHarvesterVersions(),
	)
}

// SetSize updates dimensions
func (m *CreateFormModel) SetSize(width, height int) {
	m.width = width
	m.height = height
}

func (m *CreateFormModel) initFields() {
	m.fields = []FormField{
		// [0] Installation Method
		{
			fieldType: FieldSelect,
			label:     "Installation Method",
			options:   []string{"Local", "Docker"},
			selected:  0,
		},
		// [1] Provider selection
		{
			fieldType: FieldSelect,
			label:     "Provider",
			options:   []string{"AWS", "Local VM (libvirt)", "Azure (Coming soon)", "GCP (Coming soon)"},
			selected:  0,
		},
		// [2] Credentials selection (will be populated when credentials load)
		{
			fieldType: FieldSelect,
			label:     "Credentials",
			options:   []string{"Loading..."},
			selected:  0,
		},
		// [3] Kubernetes Distribution
		{
			fieldType: FieldSelect,
			label:     "Kubernetes Distribution",
			options:   []string{"RKE2", "K3s", "Harvester"},
			selected:  0,
		},
		// [4] Cluster Name
		{
			fieldType:   FieldText,
			label:       "Cluster Name",
			input:       m.createTextInput("my-cluster", 50, 40),
			placeholder: "my-cluster",
		},
		// [5] Node Prefix
		{
			fieldType:   FieldText,
			label:       "Node Prefix",
			input:       m.createTextInput("k8s-node", 30, 40),
			placeholder: "k8s-node",
		},
		// [6] Region
		{
			fieldType:   FieldText,
			label:       "Region",
			input:       m.createTextInput("us-east-1", 20, 40),
			placeholder: "us-east-1",
		},
		// [7] Subnet ID
		{
			fieldType:   FieldText,
			label:       "Subnet ID",
			input:       m.createTextInput("subnet-xxxxx", 50, 50),
			placeholder: "subnet-xxxxx",
		},
		// [8] Security Group ID
		{
			fieldType:   FieldText,
			label:       "Security Group ID",
			input:       m.createTextInput("sg-xxxxx", 50, 50),
			placeholder: "sg-xxxxx",
		},
		// [9] OS Image (distro picker — resolves to an AMI ID at submit time).
		// Reused as the Harvester version picker on the local-VM (Vagrant) path.
		{
			fieldType: FieldSelect,
			label:     "OS Image",
			options:   awsOSImageOptions,
			selected:  0,
		},
		// [10] Custom AMI ID (only visible when OS Image == "Custom")
		{
			fieldType:   FieldText,
			label:       "Custom AMI ID",
			input:       m.createTextInput("ami-xxxxx", 50, 50),
			placeholder: "ami-xxxxx",
			hidden:      true,
		},
		// [11] Instance Type
		{
			fieldType:   FieldText,
			label:       "Instance Type",
			input:       m.createTextInput("t3.xlarge", 20, 40),
			placeholder: "t3.xlarge",
		},
		// [12] Instance Count
		{
			fieldType:   FieldText,
			label:       "Instance Count",
			input:       m.createTextInput("3", 2, 10),
			placeholder: "3",
		},
		// [13] SSH Key Name
		{
			fieldType:   FieldText,
			label:       "SSH Key Name",
			input:       m.createTextInput("my-key", 50, 40),
			placeholder: "my-key",
		},
		// [14] SSH Private Key Path
		{
			fieldType:   FieldText,
			label:       "SSH Private Key Path",
			input:       m.createTextInput("~/.ssh/my-key.pem", 100, 60),
			placeholder: "~/.ssh/my-key.pem",
		},
		// [15] SSH User
		{
			fieldType:   FieldText,
			label:       "SSH User",
			input:       m.createTextInput("ubuntu", 20, 30),
			placeholder: "ubuntu",
		},
		// [16] K8s Version
		{
			fieldType:   FieldText,
			label:       "K8s Version",
			input:       m.createTextInput("v1.33.7+rke2r1", 30, 40),
			placeholder: "v1.33.7+rke2r1",
		},
		// [17] CNI (RKE2 only)
		{
			fieldType: FieldSelect,
			label:     "CNI",
			options:   rke2.CNIPlugins,
			selected:  0,
		},
		// [18] Deploy Rancher
		{
			fieldType: FieldSelect,
			label:     "Deploy Rancher",
			options:   []string{"No", "Yes"},
			selected:  0,
		},
		// [19] Rancher Prime
		{
			fieldType: FieldSelect,
			label:     "Rancher Prime",
			options:   []string{"No", "Yes"},
			selected:  0,
		},
		// [20] Rancher Version
		{
			fieldType:   FieldText,
			label:       "Rancher Version",
			input:       m.createTextInput("2.11.7", 20, 30),
			placeholder: "2.11.7",
		},
		// [21] Bootstrap Password
		{
			fieldType:   FieldText,
			label:       "Bootstrap Password",
			input:       m.createTextInput("admin", 50, 40),
			placeholder: "admin",
		},
		// [22] Image Tag (hotfix)
		{
			fieldType:   FieldText,
			label:       "Image Tag (hotfix)",
			input:       m.createTextInput("", 60, 50),
			placeholder: "e.g. v0.0.0-hotfix-abc123.1",
		},
		// [23] Debug Mode
		{
			fieldType: FieldSelect,
			label:     "Debug Mode",
			options:   []string{"No", "Yes"},
			selected:  0,
		},
		// [24] Host Port (Docker-only)
		{
			fieldType:   FieldText,
			label:       "Host Port (HTTPS)",
			input:       m.createTextInput("443", 6, 10),
			placeholder: "443",
			hidden:      true, // Only visible in Docker mode
		},
		// [25] Harvester: Node Password
		{
			fieldType:   FieldText,
			label:       "Node Password",
			input:       m.createTextInput("p@ssword", 50, 40),
			placeholder: "p@ssword",
			hidden:      true,
		},
		// [26] Harvester: Cluster Token
		{
			fieldType:   FieldText,
			label:       "Cluster Token",
			input:       m.createTextInput("token", 60, 40),
			placeholder: "token",
			hidden:      true,
		},
		// [27] Harvester: Cluster VIP (static, outside the DHCP range .100-.200)
		{
			fieldType:   FieldText,
			label:       "Cluster VIP",
			input:       m.createTextInput("192.168.0.50", 20, 30),
			placeholder: "192.168.0.50",
			hidden:      true,
		},
		// [28] Harvester: VIP Mode (static default so the VIP is deterministic)
		{
			fieldType: FieldSelect,
			label:     "VIP Mode",
			options:   []string{"static", "DHCP"},
			selected:  0,
			hidden:    true,
		},
		// [29] Harvester: CPUs per Node
		{
			fieldType:   FieldText,
			label:       "CPUs per Node",
			input:       m.createTextInput("8", 3, 10),
			placeholder: "8",
			hidden:      true,
		},
		// [30] Harvester: Memory per Node (MB)
		{
			fieldType:   FieldText,
			label:       "Memory per Node (MB)",
			input:       m.createTextInput("16384", 7, 12),
			placeholder: "16384",
			hidden:      true,
		},
		// [31] Harvester: Disk per Node (GB)
		{
			fieldType:   FieldText,
			label:       "Disk per Node (GB)",
			input:       m.createTextInput("250", 5, 10),
			placeholder: "250",
			hidden:      true,
		},
		// [32] Harvester: Network Subnet
		{
			fieldType:   FieldText,
			label:       "Network Subnet",
			input:       m.createTextInput("192.168.0.0/24", 20, 24),
			placeholder: "192.168.0.0/24",
			hidden:      true,
		},
		// [33] Harvester: NTP Servers
		{
			fieldType:   FieldText,
			label:       "NTP Servers",
			input:       m.createTextInput("0.suse.pool.ntp.org", 100, 40),
			placeholder: "comma-separated",
			hidden:      true,
		},
		// [34] Harvester: Management Interface
		{
			fieldType:   FieldText,
			label:       "Mgmt Interface",
			input:       m.createTextInput("enp1s0", 20, 20),
			placeholder: "enp1s0",
			hidden:      true,
		},
		// [35] Harvester: Local ISO file (optional override)
		{
			fieldType:   FieldText,
			label:       "Local ISO File (optional)",
			input:       m.createTextInput("", 200, 50),
			placeholder: "/path/to/harvester-v1.4.1-amd64.iso",
			hidden:      true,
		},
		// [36] Harvester: Firmware (UEFI needs OVMF/edk2 on the host)
		{
			fieldType: FieldSelect,
			label:     "Firmware",
			options:   []string{"uefi", "bios"},
			selected:  0,
			hidden:    true,
		},
	}

	// Focus first field
	if len(m.fields) > 0 && m.fields[0].fieldType == FieldText {
		m.fields[0].input.Focus()
	}

	// Apply provider-dependent visibility (e.g. hide Credentials for Vagrant)
	m.syncProviderVisibility()
}

func (m *CreateFormModel) createTextInput(placeholder string, charLimit int, width int) textinput.Model {
	input := textinput.New()
	input.Placeholder = placeholder
	input.CharLimit = charLimit
	input.Width = width
	return input
}

// isDockerMode returns true when the Installation Method is set to Docker.
func (m *CreateFormModel) isDockerMode() bool {
	return m.fields[fieldInstallMethod].options[m.fields[fieldInstallMethod].selected] == "Docker"
}

// syncInstallMethodVisibility shows/hides fields based on the Installation Method.
// Docker mode still uses cloud infrastructure (AWS) — it only skips K8s distribution
// and installs Docker + Rancher directly on the EC2 instance.
func (m *CreateFormModel) syncInstallMethodVisibility() {
	isDocker := m.isDockerMode()

	// In Docker mode, hide K8s-specific fields only (cloud fields stay visible)
	m.fields[fieldK8sDistro].hidden = isDocker
	m.fields[fieldK8sVersion].hidden = isDocker
	m.fields[fieldCNI].hidden = isDocker || !m.isRKE2Distro()
	m.fields[fieldDeployRancher].hidden = isDocker // Always true in Docker mode

	// Host Port is only visible in Docker mode
	m.fields[fieldHostPort].hidden = !isDocker

	// Force instance count to 1 in Docker mode
	if isDocker {
		m.fields[fieldInstanceCount].input.SetValue("1")
	}

	// Always respect Custom AMI visibility
	m.syncCustomAMIVisibility()
}

// isLocalProvider returns true when the selected Provider is Vagrant (local VMM).
func (m *CreateFormModel) isLocalProvider() bool {
	provider := m.fields[fieldProvider].options[m.fields[fieldProvider].selected]
	return strings.Contains(provider, "libvirt")
}

// isRKE2Distro returns true when the selected distribution is RKE2.
func (m *CreateFormModel) isRKE2Distro() bool {
	distro := m.fields[fieldK8sDistro].options[m.fields[fieldK8sDistro].selected]
	return distro == "RKE2"
}

// selectedCNI returns the CNI plugin chosen for an RKE2 cluster, or "" for any
// other distribution (the orchestrators only read it for RKE2).
func (m *CreateFormModel) selectedCNI() string {
	if m.isDockerMode() || !m.isRKE2Distro() {
		return ""
	}
	return m.fields[fieldCNI].options[m.fields[fieldCNI].selected]
}

// isHarvesterDistro returns true when the selected distribution is Harvester.
func (m *CreateFormModel) isHarvesterDistro() bool {
	distro := m.fields[fieldK8sDistro].options[m.fields[fieldK8sDistro].selected]
	return strings.Contains(distro, "Harvester")
}

// selectOption sets a select field to the first option containing substr.
func (m *CreateFormModel) selectOption(fieldIdx int, substr string) {
	for i, opt := range m.fields[fieldIdx].options {
		if strings.Contains(opt, substr) {
			m.fields[fieldIdx].selected = i
			return
		}
	}
}

// coupleProviderAndDistro keeps Provider and Distribution consistent: Vagrant
// only runs Harvester, and Harvester only runs on Vagrant. Call after either of
// those two selects changes.
func (m *CreateFormModel) coupleProviderAndDistro(changed int) {
	switch changed {
	case fieldProvider:
		if m.isLocalProvider() {
			m.selectOption(fieldK8sDistro, "Harvester")
		} else if m.isHarvesterDistro() {
			m.selectOption(fieldK8sDistro, "RKE2")
		}
	case fieldK8sDistro:
		if m.isHarvesterDistro() {
			m.selectOption(fieldProvider, "libvirt")
		} else if m.isLocalProvider() {
			m.selectOption(fieldProvider, "AWS")
		}
	}
	m.syncProviderVisibility()
}

// awsOnlyFields are form fields that only apply to the AWS/cloud flow. They are
// hidden for the local-VM (Vagrant + Harvester) path, which is self-contained.
// Note: fieldOSImage/fieldCustomAMI are NOT here — they are reused as the
// Harvester version picker on the Vagrant path (see syncProviderVisibility).
var awsOnlyFields = []int{
	fieldCredentials, fieldRegion, fieldSubnetID, fieldSecurityGroup,
	fieldInstanceType, fieldCNI,
	fieldSSHKeyName, fieldSSHKeyPath, fieldSSHUser,
	fieldRancherPrime, fieldRancherVersion, fieldBootstrapPwd,
	fieldImageTag, fieldDebugMode, fieldHostPort,
}

// syncProviderVisibility shows/hides fields based on the selected Provider.
// Vagrant (local VMM) runs a self-contained Harvester install and does not use
// any of the AWS/cloud fields, so those are hidden; for AWS we restore them and
// defer to the install-method/AMI visibility rules.
func (m *CreateFormModel) syncProviderVisibility() {
	if m.isLocalProvider() {
		for _, idx := range awsOnlyFields {
			m.fields[idx].hidden = true
		}
		// Installation Method (Local/Docker) and K8s Version are cloud concepts.
		m.fields[fieldInstallMethod].hidden = true
		m.fields[fieldK8sVersion].hidden = true
		// Distribution (Harvester) and Deploy Rancher stay available (a prior
		// Docker-mode toggle may have hidden them).
		m.fields[fieldK8sDistro].hidden = false
		m.fields[fieldDeployRancher].hidden = false

		// Show the Harvester installer fields.
		for _, idx := range harvesterOnlyFields {
			m.fields[idx].hidden = false
		}

		// Reuse the OS Image + Custom AMI pair as the Harvester version picker.
		m.applyLocalVersionPicker()
		return
	}

	// AWS: restore everything, then let the method/AMI rules refine visibility.
	m.fields[fieldInstallMethod].hidden = false
	m.fields[fieldK8sVersion].label = "K8s Version"
	for _, idx := range awsOnlyFields {
		m.fields[idx].hidden = false
	}
	for _, idx := range harvesterOnlyFields {
		m.fields[idx].hidden = true
	}
	m.applyAWSOSImage()
	m.syncInstallMethodVisibility()
}

// Update handles messages
func (m CreateFormModel) Update(msg tea.Msg) (CreateFormModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		// Handle special keys only - let normal typing pass through
		key := msg.String()

		// Only intercept specific navigation/control keys
		switch key {
		case "esc":
			// Close profile selector if open
			if m.showProfileSelect {
				m.showProfileSelect = false
				return m, nil
			}
			// Cancel and return to cluster list
			return m, func() tea.Msg {
				return StateChangeMsg{NewState: StateClusterList}
			}

		case "ctrl+p":
			// Toggle the load-profile selector.
			if m.profiles != nil && m.profiles.HasProfiles() {
				m.showProfileSelect = !m.showProfileSelect
				m.profileSelectIndex = 0
			} else {
				m.statusMsg = "No saved profiles yet — fill the AWS fields and press ctrl+s to save one."
			}
			return m, nil

		case "ctrl+s":
			// Save the current AWS/cloud fields as a reusable profile, named
			// after the cluster. Profiles only cover the AWS infra fields.
			if m.isLocalProvider() || m.isHarvesterDistro() {
				m.statusMsg = "Profiles apply to AWS clusters only."
				return m, nil
			}
			name := strings.TrimSpace(m.fields[fieldClusterName].input.Value())
			if name == "" {
				m.statusMsg = "Enter a cluster name first — it is used as the profile name."
				return m, nil
			}
			return m, m.saveProfile(name, m.profileFromForm())

		case "enter":
			// Handle profile selection
			if m.showProfileSelect {
				profileNames := m.profiles.ListProfiles()
				if m.profileSelectIndex < len(profileNames) {
					m.loadProfileIntoForm(profileNames[m.profileSelectIndex])
					m.showProfileSelect = false
				}
				return m, nil
			}
			// Submit when a button is focused: Apply, Apply & Save, or Save.
			if m.focusIndex == len(m.fields) {
				return m.handleSubmit()
			}
			if m.focusIndex == len(m.fields)+1 {
				return m.handleSubmitSave()
			}
			if m.focusIndex == len(m.fields)+2 {
				return m.handleSaveOnly()
			}
			// Otherwise, move to next field
			m.focusIndex = m.nextVisibleFieldOrApply(m.focusIndex)
			return m, m.updateFocus()

		case "tab", "down":
			// Handle profile selector navigation
			if m.showProfileSelect {
				profileNames := m.profiles.ListProfiles()
				m.profileSelectIndex++
				if m.profileSelectIndex >= len(profileNames) {
					m.profileSelectIndex = 0
				}
				return m, nil
			}
			// Move to next visible field (including Apply button)
			m.focusIndex = m.nextVisibleFieldOrApply(m.focusIndex)
			return m, m.updateFocus()

		case "shift+tab", "up":
			// Handle profile selector navigation
			if m.showProfileSelect {
				profileNames := m.profiles.ListProfiles()
				m.profileSelectIndex--
				if m.profileSelectIndex < 0 {
					m.profileSelectIndex = len(profileNames) - 1
				}
				return m, nil
			}
			// Move to previous visible field (including Apply button)
			m.focusIndex = m.prevVisibleFieldOrApply(m.focusIndex)
			return m, m.updateFocus()

		case "left":
			// For select fields, move to previous option
			if m.focusIndex < len(m.fields) && m.fields[m.focusIndex].fieldType == FieldSelect {
				m.fields[m.focusIndex].selected--
				if m.fields[m.focusIndex].selected < 0 {
					m.fields[m.focusIndex].selected = len(m.fields[m.focusIndex].options) - 1
				}
				if m.focusIndex == fieldOSImage {
					m.syncCustomAMIVisibility()
				}
				if m.focusIndex == fieldInstallMethod {
					m.syncInstallMethodVisibility()
				}
				if m.focusIndex == fieldProvider || m.focusIndex == fieldK8sDistro {
					m.coupleProviderAndDistro(m.focusIndex)
				}
				return m, nil
			}
			// On the button row, left cycles between the buttons.
			if m.focusIndex >= len(m.fields) {
				m.focusIndex = m.prevButton(m.focusIndex)
				return m, m.updateFocus()
			}
			// Let text inputs handle left arrow

		case "right":
			// For select fields, move to next option
			if m.focusIndex < len(m.fields) && m.fields[m.focusIndex].fieldType == FieldSelect {
				m.fields[m.focusIndex].selected++
				if m.fields[m.focusIndex].selected >= len(m.fields[m.focusIndex].options) {
					m.fields[m.focusIndex].selected = 0
				}
				if m.focusIndex == fieldOSImage {
					m.syncCustomAMIVisibility()
				}
				if m.focusIndex == fieldInstallMethod {
					m.syncInstallMethodVisibility()
				}
				if m.focusIndex == fieldProvider || m.focusIndex == fieldK8sDistro {
					m.coupleProviderAndDistro(m.focusIndex)
				}
				return m, nil
			}
			// On the button row, right cycles between the buttons.
			if m.focusIndex >= len(m.fields) {
				m.focusIndex = m.nextButton(m.focusIndex)
				return m, m.updateFocus()
			}
			// Let text inputs handle right arrow
		}

	case credentialsLoadedForWizardMsg:
		m.credentials = msg.credentials
		// Update credentials field options
		if m.credentials != nil && m.credentials.HasAWSCredentials() {
			credNames := m.credentials.ListAWSCredentials()
			if len(credNames) > 0 {
				m.fields[fieldCredentials].options = credNames
				m.fields[fieldCredentials].selected = 0
				// When editing a saved cluster, restore its credential selection
				// now that the list is populated.
				m.applyPendingCredential()
			}
		}
		return m, nil

	case savedClusterEditMsg:
		if msg.err != nil {
			m.statusMsg = fmt.Sprintf("Failed to load saved cluster: %v", msg.err)
			return m, nil
		}
		m.pendingEdit = msg.sc
		m.editingSavedName = msg.sc.Name
		m.loadSavedClusterIntoForm(msg.sc)
		return m, nil

	case clusterCreatedMsg:
		// Cluster created successfully, return to cluster list
		return m, func() tea.Msg {
			return StateChangeMsg{NewState: StateClusterList}
		}

	case clusterCreationErrorMsg:
		// TODO: Show error message to user
		fmt.Printf("Error creating cluster: %v\n", msg.err)
		return m, nil

	case savedClusterSavedMsg:
		// "Apply & Save" write result. The deploy itself transitions away via
		// clusterCreatedMsg; surface only a save failure (visible if still here).
		if msg.err != nil {
			m.statusMsg = fmt.Sprintf("Cluster deploying, but save failed: %v", msg.err)
		}
		return m, nil

	case profilesLoadedForFormMsg:
		m.profiles = msg.profiles
		return m, nil

	case profileSavedMsg:
		if msg.err != nil {
			m.statusMsg = fmt.Sprintf("Failed to save profile: %v", msg.err)
			return m, nil
		}
		m.statusMsg = fmt.Sprintf("Saved profile %q. Press ctrl+p to load it.", msg.name)
		// Reload so the new profile is available to the ctrl+p selector.
		return m, m.loadProfiles()

	case amisLoadedForFormMsg:
		// amis.yaml is kept only as an optional AMI override table; the OS Image
		// picker is driven by the distro catalog (AMIs resolve at apply time).
		m.amis = msg.amis
		return m, nil

	case harvesterVersionsLoadedMsg:
		m.harvesterAvailable = msg.available
		m.harvesterCached = msg.cached
		// Refresh the picker if the Vagrant path currently owns the field.
		if m.isLocalProvider() {
			m.applyLocalVersionPicker()
		}
		return m, nil
	}

	// Update focused text input
	if m.focusIndex < len(m.fields) && m.fields[m.focusIndex].fieldType == FieldText {
		var cmd tea.Cmd
		m.fields[m.focusIndex].input, cmd = m.fields[m.focusIndex].input.Update(msg)
		return m, cmd
	}

	return m, nil
}

func (m CreateFormModel) handleSubmit() (CreateFormModel, tea.Cmd) {
	provider := m.fields[fieldProvider].options[m.fields[fieldProvider].selected]
	distro := m.fields[fieldK8sDistro].options[m.fields[fieldK8sDistro].selected]

	// Still-unimplemented cloud providers.
	if strings.Contains(provider, "Coming soon") {
		m.statusMsg = "That provider is not implemented yet."
		return m, nil
	}
	m.statusMsg = ""

	// Local VM path: Vagrant + Harvester (self-contained, no cloud credentials).
	if m.isLocalProvider() || strings.Contains(distro, "Harvester") {
		return m.handleLocalVMSubmit()
	}

	if m.isDockerMode() {
		return m.handleDockerSubmit()
	}
	return m.handleLocalSubmit(false)
}

// handleSubmitSave is the "Apply & Save" action: it deploys and also records the
// configuration as a reusable saved cluster. Saved clusters cover AWS clusters
// only (like profiles), so the local-VM and Docker paths are rejected here.
func (m CreateFormModel) handleSubmitSave() (CreateFormModel, tea.Cmd) {
	provider := m.fields[fieldProvider].options[m.fields[fieldProvider].selected]
	distro := m.fields[fieldK8sDistro].options[m.fields[fieldK8sDistro].selected]

	if strings.Contains(provider, "Coming soon") {
		m.statusMsg = "That provider is not implemented yet."
		return m, nil
	}
	if m.isLocalProvider() || strings.Contains(distro, "Harvester") || m.isDockerMode() {
		m.statusMsg = "Apply & Save supports AWS clusters only."
		return m, nil
	}
	m.statusMsg = ""
	return m.handleLocalSubmit(true)
}

// handleSaveOnly is the "Save" action: it writes (or updates) the saved cluster
// without deploying, then returns to the Saved Clusters list. AWS-only, like
// Apply & Save.
func (m CreateFormModel) handleSaveOnly() (CreateFormModel, tea.Cmd) {
	provider := m.fields[fieldProvider].options[m.fields[fieldProvider].selected]
	distro := m.fields[fieldK8sDistro].options[m.fields[fieldK8sDistro].selected]

	if strings.Contains(provider, "Coming soon") {
		m.statusMsg = "That provider is not implemented yet."
		return m, nil
	}
	if m.isLocalProvider() || strings.Contains(distro, "Harvester") || m.isDockerMode() {
		m.statusMsg = "Save supports AWS clusters only."
		return m, nil
	}

	p, problem := m.collectCloudParams()
	if problem != "" {
		m.statusMsg = problem
		return m, nil
	}
	// Save, then go to the Saved Clusters list to see the result.
	return m, tea.Batch(
		m.saveCluster(p),
		func() tea.Msg { return StateChangeMsg{NewState: StateSavedClustersList} },
	)
}

// BeginEditSavedCluster resets the form to clean defaults and loads the named
// saved cluster into it for editing. Returns the commands to populate the
// credential/AMI lists and fetch the saved config.
func (m *CreateFormModel) BeginEditSavedCluster(name string) tea.Cmd {
	m.initFields()
	m.focusIndex = 0
	m.scrollOffset = 0
	m.statusMsg = ""
	m.editingSavedName = ""
	m.pendingEdit = nil
	return tea.Batch(
		textinput.Blink,
		m.loadCredentials(),
		m.loadProfiles(),
		m.loadAMIsForForm(),
		loadHarvesterVersions(),
		loadSavedForEditCmd(name),
	)
}

// ClearEdit drops any edit-tracking so a fresh create does not rename an entry.
func (m *CreateFormModel) ClearEdit() {
	m.editingSavedName = ""
	m.pendingEdit = nil
}

// loadSavedForEditCmd fetches a saved cluster for editing.
func loadSavedForEditCmd(name string) tea.Cmd {
	return func() tea.Msg {
		saved, err := config.LoadSavedClusters("saved-clusters.yaml")
		if err != nil {
			return savedClusterEditMsg{err: err}
		}
		sc, err := saved.GetSavedCluster(name)
		if err != nil {
			return savedClusterEditMsg{err: err}
		}
		return savedClusterEditMsg{sc: sc}
	}
}

// loadSavedClusterIntoForm fills every field from a saved cluster's config. The
// credential select depends on the async-loaded list, so it is (re)applied here
// and again when credentialsLoadedForWizardMsg arrives.
func (m *CreateFormModel) loadSavedClusterIntoForm(sc *config.SavedCluster) {
	cfg := sc.Config
	if cfg == nil {
		return
	}
	getStr := func(key string) string {
		if v, ok := cfg.Provider.Config[key].(string); ok {
			return v
		}
		return ""
	}

	m.fields[fieldClusterName].input.SetValue(sc.Name)
	m.fields[fieldNodePrefix].input.SetValue(cfg.Cluster.NodePrefix)
	m.fields[fieldRegion].input.SetValue(getStr("region"))
	m.fields[fieldSubnetID].input.SetValue(getStr("subnet_id"))
	m.fields[fieldSecurityGroup].input.SetValue(getStr("security_group_id"))
	m.fields[fieldInstanceType].input.SetValue(getStr("instance_type"))
	m.fields[fieldInstanceCount].input.SetValue(fmt.Sprintf("%d", cfg.Cluster.InstanceCount))
	m.fields[fieldSSHKeyName].input.SetValue(cfg.SSH.KeyName)
	m.fields[fieldSSHKeyPath].input.SetValue(cfg.SSH.PrivateKeyPath)
	m.fields[fieldSSHUser].input.SetValue(cfg.SSH.User)
	if v, ok := cfg.Kubernetes.Config["version"].(string); ok {
		m.fields[fieldK8sVersion].input.SetValue(v)
	}
	if v, ok := cfg.Kubernetes.Config["cni"].(string); ok && v != "" {
		m.selectOption(fieldCNI, v)
	}
	m.fields[fieldRancherVersion].input.SetValue(cfg.Rancher.Version)
	m.fields[fieldBootstrapPwd].input.SetValue(cfg.Rancher.BootstrapPassword)
	m.fields[fieldImageTag].input.SetValue(cfg.Rancher.ImageTag)

	// OS image: a known distro selects its option; otherwise fall back to the
	// explicit AMI override via "Custom".
	customIdx := len(m.fields[fieldOSImage].options) - 1
	matched := false
	if distro := getStr("distro"); distro != "" {
		for i, opt := range m.fields[fieldOSImage].options {
			if opt == distro {
				m.fields[fieldOSImage].selected = i
				m.fields[fieldCustomAMI].input.SetValue("")
				matched = true
				break
			}
		}
	}
	if !matched {
		m.fields[fieldOSImage].selected = customIdx
		m.fields[fieldCustomAMI].input.SetValue(getStr("ami"))
	}
	m.syncCustomAMIVisibility()

	// Distribution and provider selects.
	switch strings.ToLower(cfg.Kubernetes.Distribution) {
	case "rke2":
		m.selectOption(fieldK8sDistro, "RKE2")
	case "k3s":
		m.selectOption(fieldK8sDistro, "K3s")
	}
	m.selectOption(fieldProvider, "AWS")

	setYesNo := func(idx int, v bool) {
		if v {
			m.selectOption(idx, "Yes")
		} else {
			m.selectOption(idx, "No")
		}
	}
	setYesNo(fieldDeployRancher, cfg.Rancher.Deploy)
	setYesNo(fieldRancherPrime, cfg.Rancher.Prime)
	setYesNo(fieldDebugMode, cfg.Rancher.Debug)

	m.applyPendingCredential()
	m.syncProviderVisibility()
}

// applyPendingCredential selects the saved cluster's credential in the field, if
// the loaded list contains it.
func (m *CreateFormModel) applyPendingCredential() {
	if m.pendingEdit == nil || m.pendingEdit.CredentialName == "" {
		return
	}
	for i, opt := range m.fields[fieldCredentials].options {
		if opt == m.pendingEdit.CredentialName {
			m.fields[fieldCredentials].selected = i
			return
		}
	}
}

// handleLocalVMSubmit builds and deploys a local Harvester cluster via Vagrant +
// libvirt. It requires none of the AWS fields (credentials, subnet, AMI, …);
// provider/orchestrator defaults fill in the rest.
// localVMParams gathers every Harvester/Vagrant form value for a local install.
type localVMParams struct {
	name          string
	nodePrefix    string
	nodeCount     int
	version       string
	isoPath       string
	deployRancher bool

	password   string
	token      string
	vip        string
	vipMode    string
	ntpServers string
	mgmtIface  string

	nodeCPU    int
	nodeMemMB  int
	nodeDiskGB int
	subnet     string
	firmware   string
}

func (m CreateFormModel) handleLocalVMSubmit() (CreateFormModel, tea.Cmd) {
	clusterName := m.fields[fieldClusterName].input.Value()
	if clusterName == "" {
		m.statusMsg = "Cluster name is required."
		return m, nil
	}

	p := localVMParams{
		name:          clusterName,
		nodePrefix:    valueOr(m.fields[fieldNodePrefix].input.Value(), "harvester-node"),
		nodeCount:     atoiOr(m.fields[fieldInstanceCount].input.Value(), 3),
		version:       m.selectedHarvesterVersion(),
		isoPath:       strings.TrimSpace(m.fields[fieldHvISOPath].input.Value()),
		deployRancher: m.fields[fieldDeployRancher].options[m.fields[fieldDeployRancher].selected] == "Yes",

		password:   valueOr(m.fields[fieldHvPassword].input.Value(), "p@ssword"),
		token:      valueOr(m.fields[fieldHvToken].input.Value(), "token"),
		vip:        valueOr(m.fields[fieldHvVIP].input.Value(), "192.168.0.131"),
		vipMode:    m.fields[fieldHvVIPMode].options[m.fields[fieldHvVIPMode].selected],
		ntpServers: valueOr(m.fields[fieldHvNTP].input.Value(), "0.suse.pool.ntp.org"),
		mgmtIface:  valueOr(m.fields[fieldHvMgmtIface].input.Value(), "enp1s0"),

		nodeCPU:    atoiOr(m.fields[fieldHvNodeCPU].input.Value(), 8),
		nodeMemMB:  atoiOr(m.fields[fieldHvNodeMem].input.Value(), 16384),
		nodeDiskGB: atoiOr(m.fields[fieldHvNodeDisk].input.Value(), 250),
		subnet:     valueOr(m.fields[fieldHvSubnet].input.Value(), "192.168.0.0/24"),
		firmware:   m.fields[fieldHvFirmware].options[m.fields[fieldHvFirmware].selected],
	}

	// A specific ISO file overrides the version picker; derive the version from
	// its filename so provider and orchestrator stay consistent.
	if p.isoPath != "" {
		if v := deriveVersionFromISOPath(p.isoPath); v != "" {
			p.version = v
		}
	}

	return m, m.createLocalVMCluster(p)
}

// valueOr returns v, or fallback when v is empty.
func valueOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

// atoiOr parses v as an int, returning fallback on empty/invalid input.
func atoiOr(v string, fallback int) int {
	v = strings.TrimSpace(v)
	if v == "" {
		return fallback
	}
	n := fallback
	if _, err := fmt.Sscanf(v, "%d", &n); err != nil {
		return fallback
	}
	return n
}

func (m CreateFormModel) handleDockerSubmit() (CreateFormModel, tea.Cmd) {
	// Docker mode reuses the cloud provider (AWS) but with docker orchestrator.
	// Collect all cloud/SSH fields the same way as Local, plus Docker-specific fields.
	provider := m.fields[fieldProvider].options[m.fields[fieldProvider].selected]
	credential := ""
	if len(m.fields[fieldCredentials].options) > 0 {
		credential = m.fields[fieldCredentials].options[m.fields[fieldCredentials].selected]
	}
	clusterName := strings.TrimSpace(m.fields[fieldClusterName].input.Value())
	nodePrefix := m.fields[fieldNodePrefix].input.Value()
	region := m.fields[fieldRegion].input.Value()
	subnet := strings.TrimSpace(m.fields[fieldSubnetID].input.Value())
	securityGroup := strings.TrimSpace(m.fields[fieldSecurityGroup].input.Value())
	osDistro, ami, imageProblem := m.selectedImage()
	instanceType := m.fields[fieldInstanceType].input.Value()
	sshKeyName := strings.TrimSpace(m.fields[fieldSSHKeyName].input.Value())
	sshPrivateKeyPath := strings.TrimSpace(m.fields[fieldSSHKeyPath].input.Value())
	sshUser := m.fields[fieldSSHUser].input.Value()
	rancherPrime := m.fields[fieldRancherPrime].options[m.fields[fieldRancherPrime].selected] == "Yes"
	rancherVersion := m.fields[fieldRancherVersion].input.Value()
	bootstrapPassword := m.fields[fieldBootstrapPwd].input.Value()
	imageTag := m.fields[fieldImageTag].input.Value()
	debugMode := m.fields[fieldDebugMode].options[m.fields[fieldDebugMode].selected] == "Yes"
	hostPort := m.fields[fieldHostPort].input.Value()

	// Validate required fields, surfacing exactly what is missing.
	if problem := validateCloudRequired(clusterName, subnet, securityGroup, imageProblem, sshKeyName, sshPrivateKeyPath); problem != "" {
		m.statusMsg = problem
		return m, nil
	}
	m.statusMsg = ""

	// Defaults
	if nodePrefix == "" {
		nodePrefix = "rancher-docker"
	}
	if region == "" {
		region = "us-east-1"
	}
	if instanceType == "" {
		instanceType = "t3.medium"
	}
	sshUser = defaultSSHUser(sshUser, osDistro)
	if rancherVersion == "" {
		rancherVersion = "2.11.7"
	}
	if bootstrapPassword == "" {
		bootstrapPassword = "admin"
	}
	if hostPort == "" {
		hostPort = "443"
	}

	// Docker mode: always deploy Rancher, always 1 instance, distribution = "docker"
	return m, m.createCluster(cloudClusterParams{
		name:              clusterName,
		provider:          provider,
		credential:        credential,
		distro:            "Docker",
		region:            region,
		subnet:            subnet,
		securityGroup:     securityGroup,
		osDistro:          osDistro,
		ami:               ami,
		instanceType:      instanceType,
		nodePrefix:        nodePrefix,
		instanceCount:     1,
		sshKeyName:        sshKeyName,
		sshPrivateKeyPath: sshPrivateKeyPath,
		sshUser:           sshUser,
		deployRancher:     true,
		rancherPrime:      rancherPrime,
		rancherVersion:    rancherVersion,
		bootstrapPassword: bootstrapPassword,
		imageTag:          imageTag,
		debugMode:         debugMode,
	})
}

func (m CreateFormModel) handleLocalSubmit(save bool) (CreateFormModel, tea.Cmd) {
	// The cloud path shells out to tofu and ansible-playbook. Refuse to start a
	// deployment that would fail partway through if either is missing.
	if len(m.missingTools) > 0 {
		m.statusMsg = "Cannot deploy: missing required tools: " +
			strings.Join(preflight.Names(m.missingTools), ", ")
		return m, nil
	}

	// Refuse to start if OpenTofu is already working on this cluster's state
	// (an apply/destroy in progress). Starting now would collide on the state
	// lock and fail; wait for the running operation to finish first.
	clusterName := strings.TrimSpace(m.fields[fieldClusterName].input.Value())
	if clusterName != "" {
		// Refuse to start a second deploy of a cluster that is already deploying
		// or running — two runs would race on the same build dir and nodes. This
		// covers the Ansible phase, which the tofu state lock below does not.
		if existing, err := config.LoadClustersConfig("config.yaml"); err == nil && existing.IsActive(clusterName) {
			status, _ := existing.GetCluster(clusterName)
			m.statusMsg = fmt.Sprintf("Cannot deploy %q: a cluster with that name is already %s. "+
				"Delete it first, or choose another name.", clusterName, status.Status)
			return m, nil
		}

		buildDir := filepath.Join("clusters", clusterName)
		if lock := preflight.StateLock(buildDir); lock != nil {
			m.statusMsg = fmt.Sprintf("Cannot deploy %q: OpenTofu is busy on it (%s). "+
				"Wait for it to finish, or if nothing is running: %s",
				clusterName, lock.Summary(), lock.ForceUnlockHint(buildDir))
			return m, nil
		}
	}

	// Collect, validate and default the form into params.
	p, problem := m.collectCloudParams()
	if problem != "" {
		m.statusMsg = problem
		return m, nil
	}
	m.statusMsg = ""

	// "Apply & Save" also records the full config as a one-click saved cluster.
	if save {
		return m, tea.Batch(m.saveCluster(p), m.createCluster(p))
	}
	return m, m.createCluster(p)
}

// collectCloudParams reads the AWS/cloud form fields into cloudClusterParams,
// applying defaults. It returns a non-empty problem string when a required field
// is missing. Shared by Apply, Apply & Save and Save.
func (m CreateFormModel) collectCloudParams() (cloudClusterParams, string) {
	clusterName := strings.TrimSpace(m.fields[fieldClusterName].input.Value())
	provider := m.fields[fieldProvider].options[m.fields[fieldProvider].selected]
	credential := ""
	if len(m.fields[fieldCredentials].options) > 0 {
		credential = m.fields[fieldCredentials].options[m.fields[fieldCredentials].selected]
	}
	k8sDistro := m.fields[fieldK8sDistro].options[m.fields[fieldK8sDistro].selected]
	nodePrefix := m.fields[fieldNodePrefix].input.Value()
	region := m.fields[fieldRegion].input.Value()
	subnet := strings.TrimSpace(m.fields[fieldSubnetID].input.Value())
	securityGroup := strings.TrimSpace(m.fields[fieldSecurityGroup].input.Value())
	osDistro, ami, imageProblem := m.selectedImage()
	instanceType := m.fields[fieldInstanceType].input.Value()
	instanceCountStr := m.fields[fieldInstanceCount].input.Value()
	sshKeyName := strings.TrimSpace(m.fields[fieldSSHKeyName].input.Value())
	sshPrivateKeyPath := strings.TrimSpace(m.fields[fieldSSHKeyPath].input.Value())
	sshUser := m.fields[fieldSSHUser].input.Value()
	k8sVersion := m.fields[fieldK8sVersion].input.Value()
	cni := m.selectedCNI()
	deployRancher := m.fields[fieldDeployRancher].options[m.fields[fieldDeployRancher].selected] == "Yes"
	rancherPrime := m.fields[fieldRancherPrime].options[m.fields[fieldRancherPrime].selected] == "Yes"
	rancherVersion := m.fields[fieldRancherVersion].input.Value()
	bootstrapPassword := m.fields[fieldBootstrapPwd].input.Value()
	imageTag := m.fields[fieldImageTag].input.Value()
	debugMode := m.fields[fieldDebugMode].options[m.fields[fieldDebugMode].selected] == "Yes"

	if problem := validateCloudRequired(clusterName, subnet, securityGroup, imageProblem, sshKeyName, sshPrivateKeyPath); problem != "" {
		return cloudClusterParams{}, problem
	}

	// Defaults
	if nodePrefix == "" {
		nodePrefix = "k8s-node"
	}
	if region == "" {
		region = "us-east-1"
	}
	if instanceType == "" {
		instanceType = "t3.xlarge"
	}
	sshUser = defaultSSHUser(sshUser, osDistro)
	if k8sVersion == "" {
		if k8sDistro == "RKE2" {
			k8sVersion = "v1.33.7+rke2r1"
		} else {
			k8sVersion = "v1.33.7+k3s1"
		}
	}
	if rancherVersion == "" {
		rancherVersion = "2.11.7"
	}
	if bootstrapPassword == "" {
		bootstrapPassword = "admin"
	}
	instanceCount := 3
	if instanceCountStr != "" {
		fmt.Sscanf(instanceCountStr, "%d", &instanceCount)
	}

	return cloudClusterParams{
		name:              clusterName,
		provider:          provider,
		credential:        credential,
		distro:            k8sDistro,
		version:           k8sVersion,
		cni:               cni,
		region:            region,
		subnet:            subnet,
		securityGroup:     securityGroup,
		osDistro:          osDistro,
		ami:               ami,
		instanceType:      instanceType,
		nodePrefix:        nodePrefix,
		instanceCount:     instanceCount,
		sshKeyName:        sshKeyName,
		sshPrivateKeyPath: sshPrivateKeyPath,
		sshUser:           sshUser,
		deployRancher:     deployRancher,
		rancherPrime:      rancherPrime,
		rancherVersion:    rancherVersion,
		bootstrapPassword: bootstrapPassword,
		imageTag:          imageTag,
		debugMode:         debugMode,
	}, ""
}

// cloudClusterParams gathers every AWS/cloud form value needed to build a
// ClusterConfig, so the "Apply" and "Apply & Save" paths share one builder.
type cloudClusterParams struct {
	name              string
	provider          string
	credential        string
	distro            string
	version           string
	cni               string
	region            string
	subnet            string
	securityGroup     string
	osDistro          string
	ami               string
	instanceType      string
	nodePrefix        string
	instanceCount     int
	sshKeyName        string
	sshPrivateKeyPath string
	sshUser           string
	deployRancher     bool
	rancherPrime      bool
	rancherVersion    string
	bootstrapPassword string
	imageTag          string
	debugMode         bool
}

// toClusterConfig builds a deployable ClusterConfig from the params. The AWS keys
// are injected by the caller — the live keys when deploying, and empty when
// saving (saved clusters keep only a credential reference).
func (p cloudClusterParams) toClusterConfig(accessKey, secretKey string) *config.ClusterConfig {
	kubernetesConfig := map[string]interface{}{config.VersionKeyFor(p.distro): p.version}
	if p.cni != "" {
		kubernetesConfig["cni"] = p.cni
	}
	return &config.ClusterConfig{
		Provider: config.ProviderSection{
			Type: strings.ToLower(p.provider),
			Config: map[string]interface{}{
				"region":            p.region,
				"instance_type":     p.instanceType,
				"subnet_id":         p.subnet,
				"security_group_id": p.securityGroup,
				"distro":            p.osDistro,
				"ami":               p.ami,
				"access_key":        accessKey,
				"secret_key":        secretKey,
			},
		},
		Kubernetes: config.KubernetesSection{
			Distribution: strings.ToLower(p.distro),
			// The orchestrators read their own version key (rke2_version,
			// k3s_version, ...), so store it under that name (PR #18 fix).
			Config: kubernetesConfig,
		},
		SSH: config.SSHSection{
			KeyName:        p.sshKeyName,
			PrivateKeyPath: p.sshPrivateKeyPath,
			User:           p.sshUser,
		},
		Cluster: config.ClusterSection{
			NodePrefix:    p.nodePrefix,
			InstanceCount: p.instanceCount,
		},
		Rancher: config.RancherSection{
			Deploy:            p.deployRancher,
			Version:           p.rancherVersion,
			Prime:             p.rancherPrime,
			BootstrapPassword: p.bootstrapPassword,
			ImageTag:          p.imageTag,
			Debug:             p.debugMode,
		},
		Status: "creating",
	}
}

// createCluster resolves the selected credential, persists the cluster to
// config.yaml and launches its deployment in the background.
func (m CreateFormModel) createCluster(p cloudClusterParams) tea.Cmd {
	return func() tea.Msg {
		creds, err := credentials.LoadCredentials("cloud-credentials.yaml")
		if err != nil {
			return clusterCreationErrorMsg{err: fmt.Errorf("failed to load credentials: %w", err)}
		}
		awsCred, err := creds.GetAWSCredential(p.credential)
		if err != nil {
			return clusterCreationErrorMsg{err: fmt.Errorf("credential not found: %w", err)}
		}

		cluster := p.toClusterConfig(awsCred.AccessKey, awsCred.SecretKey)
		if err := config.Mutate("config.yaml", func(cfg *config.ClustersConfig) {
			cfg.AddCluster(p.name, cluster)
		}); err != nil {
			return clusterCreationErrorMsg{err: fmt.Errorf("failed to save config: %w", err)}
		}

		go deployCluster(p.name, cluster)
		return clusterCreatedMsg{name: p.name}
	}
}

// saveCluster persists the current form as a reusable saved cluster — the full
// configuration with the credential kept by reference (no secrets) — to
// saved-clusters.yaml, so it can be re-deployed in one click later.
func (m CreateFormModel) saveCluster(p cloudClusterParams) tea.Cmd {
	editingSavedName := m.editingSavedName
	return func() tea.Msg {
		saved, err := config.LoadSavedClusters("saved-clusters.yaml")
		if err != nil {
			return savedClusterSavedMsg{err: err}
		}
		// When editing, a changed name renames (moves) the entry: drop the old one.
		if editingSavedName != "" && editingSavedName != p.name {
			_ = saved.DeleteSavedCluster(editingSavedName)
		}
		saved.AddSavedCluster(p.name, p.credential, p.toClusterConfig("", ""))
		if err := saved.Save("saved-clusters.yaml"); err != nil {
			return savedClusterSavedMsg{err: err}
		}
		return savedClusterSavedMsg{name: p.name}
	}
}

// createLocalVMCluster persists and deploys a local Harvester cluster (Vagrant +
// libvirt) using all the installer values collected from the form.
func (m CreateFormModel) createLocalVMCluster(p localVMParams) tea.Cmd {
	return func() tea.Msg {
		// Vagrant provider config (infrastructure: VMs, network, media).
		providerCfg := map[string]interface{}{
			"node_count":     p.nodeCount,
			"node_prefix":    p.nodePrefix,
			"node_cpu":       p.nodeCPU,
			"node_memory_mb": p.nodeMemMB,
			"node_disk_gb":   p.nodeDiskGB,
			"network_subnet": p.subnet,
			"firmware":       p.firmware,
		}
		if p.version != "" {
			providerCfg["harvester_version"] = p.version
		}
		if p.isoPath != "" {
			providerCfg["harvester_iso_path"] = p.isoPath
		}

		// Harvester orchestrator config (installer options).
		kubernetesCfg := map[string]interface{}{
			"password":       p.password,
			"cluster_token":  p.token,
			"vip":            p.vip,
			"vip_mode":       p.vipMode,
			"ntp_servers":    p.ntpServers,
			"mgmt_interface": p.mgmtIface,
		}
		if p.version != "" {
			kubernetesCfg["harvester_version"] = p.version
		}

		cluster := &config.ClusterConfig{
			Provider: config.ProviderSection{
				Type:   "libvirt",
				Config: providerCfg,
			},
			Kubernetes: config.KubernetesSection{
				Distribution: "harvester",
				Config:       kubernetesCfg,
			},
			Cluster: config.ClusterSection{
				NodePrefix:    p.nodePrefix,
				InstanceCount: p.nodeCount,
			},
			Rancher: config.RancherSection{
				Deploy: p.deployRancher,
			},
			Status: "creating",
		}

		if err := config.Mutate("config.yaml", func(cfg *config.ClustersConfig) {
			cfg.AddCluster(p.name, cluster)
		}); err != nil {
			return clusterCreationErrorMsg{err: fmt.Errorf("failed to save config: %w", err)}
		}

		go deployCluster(p.name, cluster)

		return clusterCreatedMsg{name: p.name}
	}
}

func (m *CreateFormModel) updateFocus() tea.Cmd {
	for i := range m.fields {
		if m.fields[i].fieldType == FieldText {
			if i == m.focusIndex && !m.fields[i].hidden {
				m.fields[i].input.Focus()
			} else {
				m.fields[i].input.Blur()
			}
		}
	}
	// Blur all text inputs when on the Apply button
	if m.focusIndex == len(m.fields) {
		for i := range m.fields {
			if m.fields[i].fieldType == FieldText {
				m.fields[i].input.Blur()
			}
		}
	}
	return nil
}

// syncCustomAMIVisibility shows/hides field[10] based on the OS Image selection.
// "Custom" is always the last option in field[9].
func (m *CreateFormModel) syncCustomAMIVisibility() {
	customIdx := len(m.fields[fieldOSImage].options) - 1
	isCustom := m.fields[fieldOSImage].selected == customIdx
	m.fields[fieldCustomAMI].hidden = !isCustom
	if m.fields[fieldCustomAMI].hidden {
		m.fields[fieldCustomAMI].input.Blur()
	}
}

// nextVisibleField returns the next non-hidden field index after `from`,
// wrapping around to 0 when the end is reached.
func (m *CreateFormModel) nextVisibleField(from int) int {
	n := len(m.fields)
	for step := 1; step <= n; step++ {
		idx := (from + step) % n
		if !m.fields[idx].hidden {
			return idx
		}
	}
	return from
}

// prevVisibleField returns the previous non-hidden field index before `from`,
// wrapping around to the last field when the start is reached.
func (m *CreateFormModel) prevVisibleField(from int) int {
	n := len(m.fields)
	for step := 1; step <= n; step++ {
		idx := (from - step + n) % n
		if !m.fields[idx].hidden {
			return idx
		}
	}
	return from
}

// nextVisibleFieldOrApply advances focus to the next target. Three buttons sit
// after the fields: len is [Apply], len+1 is [Apply & Save], len+2 is [Save].
func (m *CreateFormModel) nextVisibleFieldOrApply(from int) int {
	n := len(m.fields)
	if from == n {
		return n + 1 // [Apply] -> [Apply & Save]
	}
	if from == n+1 {
		return n + 2 // [Apply & Save] -> [Save]
	}
	if from == n+2 {
		return m.nextVisibleField(n - 1) // [Save] -> first visible field
	}
	// Find the next visible field after `from`, else land on [Apply].
	for step := 1; step <= n; step++ {
		idx := from + step
		if idx >= n {
			return n
		}
		if !m.fields[idx].hidden {
			return idx
		}
	}
	return n
}

// prevVisibleFieldOrApply moves focus to the previous target. Three buttons sit
// after the fields: len is [Apply], len+1 is [Apply & Save], len+2 is [Save].
func (m *CreateFormModel) prevVisibleFieldOrApply(from int) int {
	n := len(m.fields)
	if from == n+2 {
		return n + 1 // [Save] -> [Apply & Save]
	}
	if from == n+1 {
		return n // [Apply & Save] -> [Apply]
	}
	if from == n {
		// [Apply] -> last visible field
		for i := n - 1; i >= 0; i-- {
			if !m.fields[i].hidden {
				return i
			}
		}
		return 0
	}
	// From the first visible field, wrap back to the last button ([Save]).
	first := m.nextVisibleField(n - 1)
	if from == first {
		return n + 2
	}
	return m.prevVisibleField(from)
}

// nextButton cycles rightward among the three button indices with wraparound:
// [Apply] (n) -> [Apply & Save] (n+1) -> [Save] (n+2) -> [Apply].
func (m *CreateFormModel) nextButton(from int) int {
	n := len(m.fields)
	if from >= n+2 {
		return n
	}
	return from + 1
}

// prevButton cycles leftward among the three button indices with wraparound:
// [Save] (n+2) -> [Apply & Save] (n+1) -> [Apply] (n) -> [Save].
func (m *CreateFormModel) prevButton(from int) int {
	n := len(m.fields)
	if from <= n {
		return n + 2
	}
	return from - 1
}

func (m CreateFormModel) loadCredentials() tea.Cmd {
	return func() tea.Msg {
		creds, _ := credentials.LoadCredentials("cloud-credentials.yaml")
		return credentialsLoadedForWizardMsg{credentials: creds}
	}
}

func (m CreateFormModel) loadProfiles() tea.Cmd {
	return func() tea.Msg {
		profiles, _ := config.LoadProfiles("profiles.yaml")
		return profilesLoadedForFormMsg{profiles: profiles}
	}
}

func (m CreateFormModel) loadAMIsForForm() tea.Cmd {
	return func() tea.Msg {
		amis, _ := config.LoadAMIs("amis.yaml")
		return amisLoadedForFormMsg{amis: amis}
	}
}

func (m *CreateFormModel) loadProfileIntoForm(profileName string) {
	profile, err := m.profiles.GetProfile(profileName)
	if err != nil {
		return
	}

	// Load profile values into form fields
	m.fields[fieldRegion].input.SetValue(profile.Region)
	m.fields[fieldSubnetID].input.SetValue(profile.SubnetID)
	m.fields[fieldSecurityGroup].input.SetValue(profile.SecurityGroupID)

	// Restore the OS choice: a known distro selects its option; otherwise fall
	// back to the explicit AMI override via the "Custom" option.
	customIdx := len(m.fields[fieldOSImage].options) - 1 // "Custom" is always last
	matchedDistro := false
	if profile.Distro != "" {
		for i, opt := range m.fields[fieldOSImage].options {
			if opt == profile.Distro {
				m.fields[fieldOSImage].selected = i
				m.fields[fieldCustomAMI].input.SetValue("")
				matchedDistro = true
				break
			}
		}
	}
	if !matchedDistro {
		m.fields[fieldOSImage].selected = customIdx
		m.fields[fieldCustomAMI].input.SetValue(profile.AMI)
	}
	m.syncCustomAMIVisibility()

	m.selectOption(fieldCNI, "canal")

	m.fields[fieldInstanceType].input.SetValue(profile.InstanceType)
	m.fields[fieldSSHKeyName].input.SetValue(profile.SSHKeyName)
	m.fields[fieldSSHKeyPath].input.SetValue(profile.SSHPrivateKeyPath)
	m.fields[fieldSSHUser].input.SetValue(profile.SSHUser)
	if profile.CNI != "" {
		m.selectOption(fieldCNI, profile.CNI)
	}
}

// validateCloudRequired returns a user-facing message for the first missing
// required cloud/AWS field, or "" when all are present. imageProblem is the
// reason returned by selectedImage (empty when the OS choice is valid).
func validateCloudRequired(clusterName, subnet, securityGroup, imageProblem, sshKeyName, sshPrivateKeyPath string) string {
	switch {
	case clusterName == "":
		return "Cluster name is required."
	case subnet == "":
		return "Subnet ID is required."
	case securityGroup == "":
		return "Security Group ID is required."
	case imageProblem != "":
		return imageProblem
	case sshKeyName == "":
		return "SSH Key Name is required."
	case sshPrivateKeyPath == "":
		return "SSH Private Key Path is required."
	}
	return ""
}

// selectedImage returns the chosen OS as (distro, amiOverride, problem). On
// success exactly one of distro/amiOverride is set: a known distro (whose AMI is
// resolved per-region at apply time) or an explicit AMI ID for the "Custom"
// option. "Custom" with no AMI ID is the only failure case.
func (m CreateFormModel) selectedImage() (distro, ami, problem string) {
	osImageOption := m.fields[fieldOSImage].options[m.fields[fieldOSImage].selected]
	if osImageOption == customVersionOption {
		ami = strings.TrimSpace(m.fields[fieldCustomAMI].input.Value())
		if ami == "" {
			return "", "", "Custom AMI ID is required (OS Image is set to Custom)."
		}
		return "", ami, ""
	}
	return osImageOption, "", ""
}

// defaultSSHUser returns the given user, or the distro's default login user when
// empty, falling back to "ubuntu".
func defaultSSHUser(sshUser, distro string) string {
	if sshUser != "" {
		return sshUser
	}
	if d, ok := aws.FindDistro(distro); ok && d.SSHUser != "" {
		return d.SSHUser
	}
	return "ubuntu"
}

// profileFromForm collects the current AWS/cloud fields into a reusable Profile.
// The cluster name is intentionally excluded — it becomes the profile's name.
func (m CreateFormModel) profileFromForm() *config.Profile {
	distro, ami, _ := m.selectedImage()
	return &config.Profile{
		Region:            m.fields[fieldRegion].input.Value(),
		SubnetID:          m.fields[fieldSubnetID].input.Value(),
		SecurityGroupID:   m.fields[fieldSecurityGroup].input.Value(),
		Distro:            distro,
		AMI:               ami,
		InstanceType:      m.fields[fieldInstanceType].input.Value(),
		SSHKeyName:        m.fields[fieldSSHKeyName].input.Value(),
		SSHPrivateKeyPath: m.fields[fieldSSHKeyPath].input.Value(),
		SSHUser:           m.fields[fieldSSHUser].input.Value(),
		CNI:               m.selectedCNI(),
	}
}

// saveProfile persists the given profile to profiles.yaml. It reuses the shared
// profileSavedMsg (name + err); the form reloads profiles on success so the
// ctrl+p selector picks the new entry up immediately.
func (m CreateFormModel) saveProfile(name string, p *config.Profile) tea.Cmd {
	return func() tea.Msg {
		profiles, err := config.LoadProfiles("profiles.yaml")
		if err != nil {
			return profileSavedMsg{name: name, err: err}
		}
		profiles.AddProfile(name, p)
		if err := profiles.Save("profiles.yaml"); err != nil {
			return profileSavedMsg{name: name, err: err}
		}
		return profileSavedMsg{name: name}
	}
}

// View renders the form
func (m CreateFormModel) View() string {
	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("86")).
		MarginBottom(1)

	labelStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("240")).
		Width(22)

	title := titleStyle.Render("Create New Cluster")
	content := title + "\n\n"

	if len(m.missingTools) > 0 {
		warnStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("203")).Bold(true)
		content += warnStyle.Render("⚠ Missing required tools: "+
			strings.Join(preflight.Names(m.missingTools), ", ")+
			"\n  Cloud (AWS) cluster creation is disabled until they are installed.") + "\n\n"
	}

	if m.statusMsg != "" {
		statusStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Bold(true)
		content += statusStyle.Render("⚠ "+m.statusMsg) + "\n\n"
	}

	// Render all fields
	for i, field := range m.fields {
		if field.hidden {
			continue
		}
		focused := i == m.focusIndex
		label := labelStyle.Render(field.label + ":")
		if requiredCloudFields[i] {
			label += lipgloss.NewStyle().Foreground(lipgloss.Color("203")).Bold(true).Render("*")
		}

		var fieldView string

		if field.fieldType == FieldSelect {
			// Render select field
			selectedValue := ""
			if len(field.options) > 0 && field.selected >= 0 && field.selected < len(field.options) {
				selectedValue = field.options[field.selected]
			}

			if focused {
				fieldView = lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Render("▶ ") + label + " "
				fieldView += lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("86")).Render(selectedValue)
				fieldView += lipgloss.NewStyle().Faint(true).Render(" ◀ ▶")
			} else {
				fieldView = "  " + label + " " + selectedValue
			}
		} else {
			// Render text input field
			if focused {
				fieldView = lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Render("▶ ") + label + " " + field.input.View()
			} else {
				fieldView = "  " + label + " " + field.input.View()
			}
		}

		content += fieldView + "\n"
	}

	// Docker mode warning
	if m.isDockerMode() {
		content += "\n" + lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Render("  ⚠ Docker install is for dev/test only.") + "\n"
	}

	// Buttons: [ Apply ] and [ Apply & Save ].
	focusedBtn := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	idleBtn := lipgloss.NewStyle().Foreground(lipgloss.Color("240"))

	apply := "  [ Apply ]"
	if m.focusIndex == len(m.fields) {
		apply = focusedBtn.Render("▶ [ Apply ]")
	} else {
		apply = idleBtn.Render(apply)
	}
	applySave := "  [ Apply & Save ]"
	if m.focusIndex == len(m.fields)+1 {
		applySave = focusedBtn.Render("▶ [ Apply & Save ]")
	} else {
		applySave = idleBtn.Render(applySave)
	}
	save := "  [ Save ]"
	if m.focusIndex == len(m.fields)+2 {
		save = focusedBtn.Render("▶ [ Save ]")
	} else {
		save = idleBtn.Render(save)
	}
	content += "\n" + apply + "    " + applySave + "    " + save + "\n"

	help := lipgloss.NewStyle().
		Faint(true).
		Render("\nenter: next/apply • ctrl+p: load profile • ctrl+s: save profile • esc: cancel • tab/↓: next • shift+tab/↑: prev • ◀/▶: select\n* = required")

	view := lipgloss.NewStyle().
		Padding(2, 4).
		Render(content + help)

	// Show profile selector overlay if active
	if m.showProfileSelect && m.profiles != nil {
		view = m.renderProfileSelector(view)
	}

	return view
}

func (m CreateFormModel) renderProfileSelector(baseView string) string {
	profileNames := m.profiles.ListProfiles()
	if len(profileNames) == 0 {
		return baseView
	}

	selectorStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("62")).
		Padding(1, 2).
		Background(lipgloss.Color("235"))

	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("86"))

	selector := titleStyle.Render("Load Profile") + "\n\n"

	for i, name := range profileNames {
		if i == m.profileSelectIndex {
			selector += lipgloss.NewStyle().
				Foreground(lipgloss.Color("205")).
				Render("▶ " + name + "\n")
		} else {
			selector += "  " + name + "\n"
		}
	}

	selector += "\n" + lipgloss.NewStyle().Faint(true).Render("enter: load • esc: cancel")

	selectorBox := selectorStyle.Render(selector)

	// Overlay the selector in the center
	return lipgloss.Place(
		m.width, m.height,
		lipgloss.Center, lipgloss.Center,
		selectorBox,
		lipgloss.WithWhitespaceChars(" "),
		lipgloss.WithWhitespaceForeground(lipgloss.Color("0")),
	)
}

// deployCluster runs the cluster deployment in background using the actual workflow
func deployCluster(name string, clusterConfig *config.ClusterConfig) {
	// Create log file for this deployment
	logPath := fmt.Sprintf("logs/%s.log", name)
	os.MkdirAll("logs", 0o755)

	// Create log file
	logFile, err := os.Create(logPath)
	if err != nil {
		updateClusterStatus(name, "failed")
		return
	}
	defer logFile.Close()

	// Helper to write logs
	writeLog := func(message string) {
		timestamp := getTimestamp()
		logLine := fmt.Sprintf("[%s] %s\n", timestamp, message)
		logFile.WriteString(logLine)
		logFile.Sync() // Flush to disk immediately
	}

	// Register this deploy so a concurrent deploy/delete is refused and a delete
	// (or the abort action) can cancel it mid-flight.
	ctx, release, ok := deployMgr.begin(name, true)
	if !ok {
		writeLog("ERROR: another operation is already running for this cluster; aborting.")
		updateClusterStatus(name, "failed")
		return
	}
	defer release()

	writeLog(fmt.Sprintf("=== Starting deployment for cluster: %s ===", name))
	writeLog("Converting cluster configuration...")

	// Convert ClusterConfig to config.Config for the workflow
	cfg := clusterConfig.ToModernConfig()
	cfg.ClusterName = name

	writeLog(fmt.Sprintf("Provider: %s", cfg.Provider))
	writeLog(fmt.Sprintf("Orchestrator: %s", cfg.Orchestrator))
	writeLog(fmt.Sprintf("Instance Count: %d", cfg.InstanceCount))

	// Create build directory for this cluster
	buildDir := filepath.Join("clusters", name)
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		writeLog(fmt.Sprintf("ERROR: Failed to create build directory: %v", err))
		updateClusterStatus(name, "failed")
		return
	}

	writeLog(fmt.Sprintf("Build directory: %s", buildDir))

	// Guard against a state-lock collision: if OpenTofu is already operating on
	// this cluster's state (an apply/destroy in flight), abort before running
	// tofu rather than failing partway with "Error acquiring the state lock".
	if lock := preflight.StateLock(buildDir); lock != nil {
		writeLog(fmt.Sprintf("ERROR: OpenTofu is already working on this cluster (%s). "+
			"Aborting to avoid a state-lock conflict. Wait for it to finish, or if nothing "+
			"is running: %s", lock.Summary(), lock.ForceUnlockHint(buildDir)))
		updateClusterStatus(name, "failed")
		return
	}

	// Update cluster config with build directory
	clusterConfig.BuildDir = buildDir
	_ = config.Mutate("config.yaml", func(cfg *config.ClustersConfig) {
		cfg.AddCluster(name, clusterConfig)
	})

	// Create the workflow runner
	writeLog("Creating workflow runner...")
	runner, err := workflow.NewModularRunner(cfg, core.GlobalRegistry)
	if err != nil {
		writeLog(fmt.Sprintf("ERROR: Failed to create runner: %v", err))
		updateClusterStatus(name, "failed")
		return
	}

	// Redirect runner output to log file
	writeLog("Starting infrastructure deployment...")

	// Run the deployment with output capture
	if err := runDeploymentWithLogging(ctx, runner, buildDir, logFile, writeLog); err != nil {
		// Distinguish an operator-requested abort (delete/abort cancelled the
		// context) from a real failure, so the status reflects what happened.
		if ctx.Err() != nil {
			writeLog("Deployment aborted.")
			updateClusterStatus(name, "aborted")
			return
		}
		writeLog(fmt.Sprintf("ERROR: Deployment failed: %v", err))
		updateClusterStatus(name, "failed")
		return
	}

	writeLog(fmt.Sprintf("✓ Cluster %s deployed successfully!", name))

	// Get outputs and update cluster config
	if outputs, err := runner.Provider.GetOutputs(ctx, buildDir); err == nil {
		clusterConfig.InstanceIPs = outputs.InstanceIPs
		clusterConfig.InstanceDNS = outputs.InstanceDNSNames
		if len(outputs.InstanceDNSNames) > 0 {
			clusterConfig.RancherURL = fmt.Sprintf("https://%s", outputs.InstanceDNSNames[0])
		}
		// Harvester (libvirt) dashboard lives on the VIP; surface it as the URL.
		if vip, ok := clusterConfig.Kubernetes.Config["vip"].(string); ok && vip != "" {
			clusterConfig.RancherURL = fmt.Sprintf("https://%s", vip)
		}
		_ = config.Mutate("config.yaml", func(cfg *config.ClustersConfig) {
			cfg.AddCluster(name, clusterConfig)
		})

		writeLog(fmt.Sprintf("Instance IPs: %v", outputs.InstanceIPs))
		writeLog(fmt.Sprintf("Instance DNS: %v", outputs.InstanceDNSNames))
	}

	// Update cluster status to running
	updateClusterStatus(name, "running")
}

// runDeploymentWithLogging runs the deployment and captures all output
func runDeploymentWithLogging(ctx context.Context, runner *workflow.ModularRunner, buildDir string, logFile *os.File, writeLog func(string)) error {
	// Create a multi-writer to write to both log file and capture output
	oldStdout := os.Stdout
	oldStderr := os.Stderr

	// Create a pipe to capture output
	r, w, _ := os.Pipe()
	os.Stdout = w
	os.Stderr = w

	// Channel to signal completion
	done := make(chan error, 1)

	// Goroutine to copy output to log file
	go func() {
		buf := make([]byte, 1024)
		for {
			n, err := r.Read(buf)
			if n > 0 {
				logFile.Write(buf[:n])
				logFile.Sync()
			}
			if err != nil {
				break
			}
		}
	}()

	// Run the deployment
	go func() {
		done <- runner.RunWithBuildDir(ctx, buildDir)
	}()

	// Wait for completion
	err := <-done

	// Restore stdout/stderr
	w.Close()
	os.Stdout = oldStdout
	os.Stderr = oldStderr

	return err
}

// getTimestamp returns a formatted timestamp
func getTimestamp() string {
	return time.Now().Format("15:04:05")
}

// updateClusterStatus updates the status of a cluster in config.yaml. It runs as
// one locked read-modify-write so it can never resurrect a cluster another
// goroutine deleted between load and save: if the cluster is gone when the
// transaction runs, the update is a no-op.
func updateClusterStatus(name, status string) {
	_ = config.Mutate("config.yaml", func(cfg *config.ClustersConfig) {
		cluster, exists := cfg.GetCluster(name)
		if !exists {
			return
		}
		cluster.Status = status
		cfg.AddCluster(name, cluster)
	})
}

// Message types
type credentialsLoadedForWizardMsg struct {
	credentials *credentials.CloudCredentials
}

type clusterCreatedMsg struct {
	name string
}

type clusterCreationErrorMsg struct {
	err error
}

// savedClusterSavedMsg reports the outcome of an "Apply & Save" write to
// saved-clusters.yaml.
type savedClusterSavedMsg struct {
	name string
	err  error
}

// savedClusterEditMsg delivers a saved cluster loaded for editing in the form.
type savedClusterEditMsg struct {
	sc  *config.SavedCluster
	err error
}

type profilesLoadedForFormMsg struct {
	profiles *config.ProfilesConfig
}

type amisLoadedForFormMsg struct {
	amis *config.AMIsConfig
}
