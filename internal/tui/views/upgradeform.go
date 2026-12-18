package views

import (
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/Felipalds/rancher-tui/internal/config"
	"github.com/Felipalds/rancher-tui/internal/rancherimg"
	"github.com/Felipalds/rancher-tui/internal/upgrade"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Focus index layout for the upgrade form.
//
//	0 version        (input 0)
//	1 prime          (select)
//	2 customImage    (input 1)
//	3 agentImage     (input 2)
//	4 replicas       (input 3)
//	5 auditLog       (select)
//	6 auditLogLevel  (input 4)
//	7 imageTag       (input 5)
//	8 debug          (select)
//	9 submit
const upgradeMaxFocus = 9

// focusToInput maps a focusIndex to the text-input slot it drives. Focus indices
// not present here are selects (1, 5, 8) or the submit button (9).
var focusToInput = map[int]int{0: 0, 2: 1, 3: 2, 4: 3, 6: 4, 7: 5}

// UpgradeFormModel is the TUI form for upgrading Rancher on an existing cluster.
type UpgradeFormModel struct {
	width       int
	height      int
	clusterName string
	cluster     *config.ClusterConfig

	inputs     []textinput.Model
	focusIndex int

	// Select fields
	primeEnabled    bool
	auditLogEnabled bool
	debugEnabled    bool
}

// NewUpgradeFormModel creates a new upgrade form.
func NewUpgradeFormModel() UpgradeFormModel {
	m := UpgradeFormModel{
		width:  80,
		height: 20,
		inputs: make([]textinput.Model, 6),
	}

	// 0: Target Version (drives the Helm chart --version)
	m.inputs[0] = textinput.New()
	m.inputs[0].Placeholder = "2.15.4"
	m.inputs[0].CharLimit = 20
	m.inputs[0].Width = 40

	// 1: Custom Image (full ref; overrides Prime/latest image when set)
	m.inputs[1] = textinput.New()
	m.inputs[1].Placeholder = "e.g. ghcr.io/you/rancher:fix-tag (blank = Prime/latest)"
	m.inputs[1].CharLimit = 200
	m.inputs[1].Width = 60

	// 2: Agent Image (optional; blank = derived from Custom Image)
	m.inputs[2] = textinput.New()
	m.inputs[2].Placeholder = "blank = auto (rancher -> rancher-agent)"
	m.inputs[2].CharLimit = 200
	m.inputs[2].Width = 60

	// 3: Replicas
	m.inputs[3] = textinput.New()
	m.inputs[3].Placeholder = "1"
	m.inputs[3].CharLimit = 2
	m.inputs[3].Width = 10

	// 4: Audit Log Level
	m.inputs[4] = textinput.New()
	m.inputs[4].Placeholder = "1"
	m.inputs[4].CharLimit = 1
	m.inputs[4].Width = 10

	// 5: Image Tag (hotfix tag for the Prime/latest image; ignored when Custom Image is set)
	m.inputs[5] = textinput.New()
	m.inputs[5].Placeholder = "e.g. v0.0.0-hotfix-abc123.1"
	m.inputs[5].CharLimit = 60
	m.inputs[5].Width = 50

	return m
}

// Init returns the blink command for cursor.
func (m UpgradeFormModel) Init() tea.Cmd {
	return textinput.Blink
}

// SetSize updates dimensions.
func (m *UpgradeFormModel) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// SetCluster configures the form for a specific cluster and pre-fills fields.
func (m *UpgradeFormModel) SetCluster(clusterName string) tea.Cmd {
	m.clusterName = clusterName
	m.focusIndex = 0

	return func() tea.Msg {
		cfg, err := config.LoadClustersConfig("config.yaml")
		if err != nil {
			return upgradeClusterLoadedMsg{err: err}
		}
		cluster, exists := cfg.GetCluster(clusterName)
		if !exists {
			return upgradeClusterLoadedMsg{err: fmt.Errorf("cluster %q not found", clusterName)}
		}
		return upgradeClusterLoadedMsg{cluster: cluster}
	}
}

// Update handles messages.
func (m UpgradeFormModel) Update(msg tea.Msg) (UpgradeFormModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc":
			return m, func() tea.Msg {
				return StateChangeMsg{NewState: StateClusterList}
			}

		case "left", "right":
			// Toggle select fields
			if m.focusIndex == 1 {
				m.primeEnabled = !m.primeEnabled
				return m, nil
			}
			if m.focusIndex == 5 {
				m.auditLogEnabled = !m.auditLogEnabled
				return m, nil
			}
			if m.focusIndex == 8 {
				m.debugEnabled = !m.debugEnabled
				return m, nil
			}

		case "tab", "down":
			m.focusIndex++
			if m.focusIndex > upgradeMaxFocus {
				m.focusIndex = 0
			}
			return m, m.updateFocus()

		case "shift+tab", "up":
			m.focusIndex--
			if m.focusIndex < 0 {
				m.focusIndex = upgradeMaxFocus
			}
			return m, m.updateFocus()

		case "enter":
			if m.focusIndex == upgradeMaxFocus {
				// Submit
				return m, m.startUpgrade()
			}
			// Move to next field
			m.focusIndex++
			if m.focusIndex > upgradeMaxFocus {
				m.focusIndex = 0
			}
			return m, m.updateFocus()
		}

	case upgradeClusterLoadedMsg:
		if msg.err != nil {
			return m, func() tea.Msg {
				return StateChangeMsg{NewState: StateClusterList}
			}
		}
		m.cluster = msg.cluster
		m.primeEnabled = msg.cluster.Rancher.Prime
		m.inputs[0].SetValue(msg.cluster.Rancher.Version)
		m.inputs[1].SetValue("") // custom image: not stored on the cluster, opt-in each upgrade
		m.inputs[2].SetValue("") // agent image: not stored, opt-in
		m.inputs[3].SetValue(fmt.Sprintf("%d", clusterReplicas(msg.cluster)))
		m.inputs[4].SetValue("1")
		m.auditLogEnabled = msg.cluster.Rancher.AuditLog
		if msg.cluster.Rancher.AuditLogLevel > 0 {
			m.inputs[4].SetValue(fmt.Sprintf("%d", msg.cluster.Rancher.AuditLogLevel))
		}
		m.inputs[5].SetValue(msg.cluster.Rancher.ImageTag)
		m.debugEnabled = msg.cluster.Rancher.Debug
		m.inputs[0].Focus()
		return m, nil

	case upgradeFinishedMsg:
		return m, func() tea.Msg {
			return StateChangeMsg{NewState: StateClusterList}
		}
	}

	// Update focused text input
	cmd := m.updateInputs(msg)
	return m, cmd
}

// View renders the upgrade form.
func (m UpgradeFormModel) View() string {
	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("86")).
		MarginBottom(1)

	labelStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("240")).
		Width(22)

	primeLabel := ""
	if m.cluster != nil && m.cluster.Rancher.Prime {
		primeLabel = " (Prime)"
	}

	title := titleStyle.Render(fmt.Sprintf("Upgrade Rancher%s: %s", primeLabel, m.clusterName))
	form := title + "\n\n"

	// textField renders a label + the given text input at focusIndex fi.
	textField := func(fi int, labelText string, input textinput.Model) string {
		label := labelStyle.Render(labelText)
		if m.focusIndex == fi {
			return lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Render("▶ ") + label + " " + input.View() + "\n"
		}
		return "  " + label + " " + input.View() + "\n"
	}

	// selectField renders a label + a Yes/No toggle at focusIndex fi.
	selectField := func(fi int, labelText string, on bool) string {
		label := labelStyle.Render(labelText)
		val := "No"
		if on {
			val = "Yes"
		}
		if m.focusIndex == fi {
			s := lipgloss.NewStyle().Foreground(lipgloss.Color("205")).Render("▶ ") + label + " "
			s += lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("86")).Render(val)
			return s + lipgloss.NewStyle().Faint(true).Render(" ◀ ▶") + "\n"
		}
		return "  " + label + " " + val + "\n"
	}

	form += textField(0, "Target Version:", m.inputs[0])
	form += selectField(1, "Prime:", m.primeEnabled)
	form += textField(2, "Custom Image:", m.inputs[1])
	form += textField(3, "Agent Image:", m.inputs[2])
	form += textField(4, "Replicas:", m.inputs[3])
	form += selectField(5, "Audit Log:", m.auditLogEnabled)
	form += textField(6, "Audit Log Level:", m.inputs[4])
	form += textField(7, "Image Tag (hotfix):", m.inputs[5])
	form += selectField(8, "Debug Mode:", m.debugEnabled)

	// Apply button
	if m.focusIndex == upgradeMaxFocus {
		form += "\n" + lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205")).Render("▶ [ Apply ]") + "\n"
	} else {
		form += "\n" + lipgloss.NewStyle().Foreground(lipgloss.Color("240")).Render("  [ Apply ]") + "\n"
	}

	hint := "Custom Image overrides the Prime/latest image (tag parsed from the ref); Agent Image blank = auto."
	form += "\n" + lipgloss.NewStyle().Faint(true).Render(hint)
	form += "\n" + lipgloss.NewStyle().Faint(true).Render("enter: next/apply • shift+tab/↑: prev • ◀/▶: toggle • esc: cancel")

	return lipgloss.NewStyle().Padding(2, 4).Render(form)
}

func (m *UpgradeFormModel) updateFocus() tea.Cmd {
	for fi, ii := range focusToInput {
		if m.focusIndex == fi {
			m.inputs[ii].Focus()
		} else {
			m.inputs[ii].Blur()
		}
	}
	// Blur all when on a select or the submit button.
	if _, isInput := focusToInput[m.focusIndex]; !isInput {
		for i := range m.inputs {
			m.inputs[i].Blur()
		}
	}
	return nil
}

func (m *UpgradeFormModel) updateInputs(msg tea.Msg) tea.Cmd {
	if ii, ok := focusToInput[m.focusIndex]; ok {
		var cmd tea.Cmd
		m.inputs[ii], cmd = m.inputs[ii].Update(msg)
		return cmd
	}
	return nil
}

// dockerUpgradeImage picks the Rancher server image ref for a Docker upgrade. A
// custom image overrides everything; otherwise Prime is edition/version-aware
// (<2.16 registry.suse.com/rancher/rancher, >=2.16
// registry.rancher.com/rancher/rancher-server) and community uses Docker Hub
// rancher/rancher.
func dockerUpgradeImage(customImage string, prime bool, targetVersion, imageTag string) string {
	if customImage != "" {
		return customImage
	}
	if prime {
		return rancherimg.PrimeDockerImage(targetVersion, imageTag)
	}
	tag := "v" + targetVersion
	if imageTag != "" {
		tag = imageTag
	}
	return "rancher/rancher:" + tag
}

// clusterReplicas returns the Rancher replica count to pre-fill the upgrade form
// with, derived from the cluster's node count (configured instance count, else the
// number of known instance IPs), falling back to 1.
func clusterReplicas(c *config.ClusterConfig) int {
	if c == nil {
		return 1
	}
	if n := c.Cluster.InstanceCount; n > 0 {
		return n
	}
	if n := len(c.InstanceIPs); n > 0 {
		return n
	}
	return 1
}

// canStartUpgrade reports whether a new upgrade may begin for a cluster whose
// persisted status is status and whose recorded owner process is ownerPID, given
// the running process currentPID.
//
// An upgrade already in progress must not be started again: two concurrent `helm
// upgrade` runs against the same release contend on Helm's per-release lock and
// can wedge it in pending-upgrade. But the runner executes in a goroutine, so an
// "upgrading" status is a *live* lock only while its owner is this same process.
// A status left behind by a TUI that exited mid-upgrade (the user pressed
// q/Ctrl+C) names a process that is gone — and since config.yaml persists, that
// stale status would otherwise block every future attempt forever. Treat an
// "upgrading" owned by any other (or no) process as stale and allow the retry.
func canStartUpgrade(status string, ownerPID, currentPID int) bool {
	if status != "upgrading" {
		return true
	}
	return ownerPID != currentPID
}

// failUpgrade marks a cluster's upgrade as failed and releases its upgrade
// ownership, so the recorded owner PID never lingers in config.yaml once the run
// has left the "upgrading" state.
func failUpgrade(clusterName string) {
	_ = config.Mutate("config.yaml", func(cfg *config.ClustersConfig) {
		c, exists := cfg.GetCluster(clusterName)
		if !exists {
			return
		}
		c.Status = "upgrade-failed"
		c.UpgradePID = 0
		cfg.AddCluster(clusterName, c)
	})
}

func (m UpgradeFormModel) startUpgrade() tea.Cmd {
	clusterName := m.clusterName
	targetVersion := m.inputs[0].Value()
	customImage := m.inputs[1].Value()
	agentImage := m.inputs[2].Value()
	replicasStr := m.inputs[3].Value()
	auditLog := m.auditLogEnabled
	auditLogLevel := 1
	fmt.Sscanf(m.inputs[4].Value(), "%d", &auditLogLevel)
	imageTag := m.inputs[5].Value()
	debug := m.debugEnabled
	prime := m.primeEnabled

	replicas := 1
	fmt.Sscanf(replicasStr, "%d", &replicas)

	return func() tea.Msg {
		// Load the cluster and set status to "upgrading" in one locked
		// transaction, capturing the cluster for the rest of the run. If an
		// upgrade is already running, refuse: two concurrent helm upgrades against
		// the same release contend on Helm's per-release lock and can wedge it in
		// pending-upgrade.
		var cluster *config.ClusterConfig
		var busy bool
		pid := os.Getpid()
		if err := config.Mutate("config.yaml", func(cfg *config.ClustersConfig) {
			c, exists := cfg.GetCluster(clusterName)
			if !exists {
				return
			}
			if !canStartUpgrade(c.Status, c.UpgradePID, pid) {
				busy = true
				return
			}
			c.Status = "upgrading"
			c.UpgradePID = pid
			cfg.AddCluster(clusterName, c)
			cluster = c
		}); err != nil {
			return upgradeFinishedMsg{err: err}
		}
		if busy {
			return upgradeFinishedMsg{err: fmt.Errorf("an upgrade is already in progress for cluster %q", clusterName)}
		}
		if cluster == nil {
			return upgradeFinishedMsg{err: fmt.Errorf("cluster %q not found", clusterName)}
		}

		hostname := ""
		if len(cluster.InstanceDNS) > 0 {
			hostname = cluster.InstanceDNS[0]
		} else if len(cluster.InstanceIPs) > 0 {
			hostname = cluster.InstanceIPs[0]
		}

		initIP := ""
		if len(cluster.InstanceIPs) > 0 {
			initIP = cluster.InstanceIPs[0]
		}

		if cluster.Kubernetes.Distribution == "docker" {
			// Docker Rancher on cloud: SSH in and run docker stop/rm/run
			go runDockerUpgrade(clusterName, initIP, cluster.SSH.PrivateKeyPath, cluster.SSH.User,
				targetVersion, prime, cluster.Rancher.BootstrapPassword, imageTag, customImage, agentImage, debug)
		} else {
			// K8s cluster: upgrade via Ansible/Helm
			go runUpgrade(clusterName, upgrade.UpgradeConfig{
				ClusterName:       clusterName,
				Distribution:      cluster.Kubernetes.Distribution,
				InitIP:            initIP,
				SSHPrivateKeyPath: cluster.SSH.PrivateKeyPath,
				SSHUser:           cluster.SSH.User,
				Hostname:          hostname,
				RancherVersion:    targetVersion,
				BootstrapPassword: cluster.Rancher.BootstrapPassword,
				Prime:             prime,
				Replicas:          replicas,
				AuditLog:          auditLog,
				AuditLogLevel:     auditLogLevel,
				ImageTag:          imageTag,
				Debug:             debug,
				CustomImage:       customImage,
				AgentImage:        agentImage,
			})
		}

		return upgradeFinishedMsg{}
	}
}

// runUpgrade runs the actual upgrade in a background goroutine.
func runUpgrade(clusterName string, cfg upgrade.UpgradeConfig) {
	logPath := fmt.Sprintf("logs/%s-upgrade.log", clusterName)
	os.MkdirAll("logs", 0755)
	logFile, _ := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)

	writeLog := func(message string) {
		if logFile != nil {
			fmt.Fprintf(logFile, "[%s] %s\n", time.Now().Format("15:04:05"), message)
			logFile.Sync()
		}
	}

	writeLog(fmt.Sprintf("=== Starting Rancher upgrade for cluster: %s ===", clusterName))
	writeLog(fmt.Sprintf("Target version: %s, Prime: %v", cfg.RancherVersion, cfg.Prime))
	if cfg.CustomImage != "" {
		writeLog(fmt.Sprintf("Custom image: %s (agent: %s)", cfg.CustomImage, cfg.AgentImage))
	}

	runner := upgrade.NewRunner(cfg)
	if err := runner.Run(logFile); err != nil {
		writeLog(fmt.Sprintf("ERROR: Upgrade failed: %v", err))
		failUpgrade(clusterName)
		if logFile != nil {
			logFile.Close()
		}
		return
	}

	writeLog("Upgrade completed successfully!")

	// Update config.yaml with new version and audit log settings
	_ = config.Mutate("config.yaml", func(clustersConfig *config.ClustersConfig) {
		if cluster, exists := clustersConfig.GetCluster(clusterName); exists {
			cluster.Rancher.Version = cfg.RancherVersion
			cluster.Rancher.AuditLog = cfg.AuditLog
			cluster.Rancher.AuditLogLevel = cfg.AuditLogLevel
			cluster.Rancher.ImageTag = cfg.ImageTag
			cluster.Rancher.Debug = cfg.Debug
			cluster.Rancher.Prime = cfg.Prime
			cluster.Status = "running"
			cluster.UpgradePID = 0
			clustersConfig.AddCluster(clusterName, cluster)
		}
	})

	if logFile != nil {
		logFile.Close()
	}
}

// runDockerUpgrade handles Rancher upgrade for Docker-based clusters on cloud.
// It SSHs into the remote host and runs docker stop/rm/run with the new version.
func runDockerUpgrade(clusterName, initIP, sshKeyPath, sshUser, targetVersion string, prime bool, bootstrapPassword, imageTag, customImage, agentImage string, debug bool) {
	logPath := fmt.Sprintf("logs/%s-upgrade.log", clusterName)
	os.MkdirAll("logs", 0755)
	logFile, _ := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)

	writeLog := func(message string) {
		if logFile != nil {
			fmt.Fprintf(logFile, "[%s] %s\n", time.Now().Format("15:04:05"), message)
			logFile.Sync()
		}
	}

	// Build the new image reference. A Custom Image overrides everything.
	fullImage := dockerUpgradeImage(customImage, prime, targetVersion, imageTag)

	writeLog(fmt.Sprintf("=== Starting Docker Rancher upgrade for cluster: %s ===", clusterName))
	writeLog(fmt.Sprintf("Target image: %s", fullImage))
	writeLog(fmt.Sprintf("Host: %s@%s", sshUser, initIP))

	// Build the remote docker commands
	dockerCmds := fmt.Sprintf(
		"docker stop rancher && docker rm rancher && docker run -d --name rancher --restart=unless-stopped --privileged -p 80:80 -p 443:443 -v rancher-data:/var/lib/rancher -e CATTLE_BOOTSTRAP_PASSWORD=%s",
		bootstrapPassword,
	)
	if debug {
		dockerCmds += " -e CATTLE_DEBUG=true"
	}
	if prime {
		dockerCmds += " -e RANCHER_VERSION_TYPE=prime -e CATTLE_BASE_UI_BRAND=suse"
	}
	if customImage != "" && agentImage != "" {
		dockerCmds += " -e CATTLE_AGENT_IMAGE=" + agentImage
	}
	dockerCmds += " " + fullImage

	// SSH into the remote host and run the upgrade
	sshArgs := []string{
		"-o", "StrictHostKeyChecking=no",
		"-i", sshKeyPath,
		fmt.Sprintf("%s@%s", sshUser, initIP),
		dockerCmds,
	}

	writeLog(fmt.Sprintf("Running SSH command: ssh %s@%s ...", sshUser, initIP))

	cmd := exec.Command("ssh", sshArgs...)
	if logFile != nil {
		cmd.Stdout = logFile
		cmd.Stderr = logFile
	}

	if err := cmd.Run(); err != nil {
		writeLog(fmt.Sprintf("ERROR: Upgrade failed: %v", err))
		failUpgrade(clusterName)
		if logFile != nil {
			logFile.Close()
		}
		return
	}

	writeLog("Docker Rancher upgrade completed successfully!")

	// Update config.yaml with new version
	_ = config.Mutate("config.yaml", func(clustersConfig *config.ClustersConfig) {
		if cluster, exists := clustersConfig.GetCluster(clusterName); exists {
			cluster.Rancher.Version = targetVersion
			cluster.Rancher.ImageTag = imageTag
			cluster.Rancher.Debug = debug
			cluster.Rancher.Prime = prime
			cluster.Status = "running"
			cluster.UpgradePID = 0
			clustersConfig.AddCluster(clusterName, cluster)
		}
	})

	if logFile != nil {
		logFile.Close()
	}
}

// Message types
type upgradeClusterLoadedMsg struct {
	cluster *config.ClusterConfig
	err     error
}

type upgradeFinishedMsg struct {
	err error
}
