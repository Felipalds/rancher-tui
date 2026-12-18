package upgrade

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Felipalds/rancher-tui/internal/generator"
	"github.com/Felipalds/rancher-tui/internal/rancherimg"
)

// UpgradeConfig holds all parameters needed to upgrade Rancher on a cluster.
type UpgradeConfig struct {
	ClusterName       string
	Distribution      string // "rke2" or "k3s"
	InitIP            string // first instance IP
	SSHPrivateKeyPath string
	SSHUser           string
	Hostname          string // DNS name or sslip.io address for --set hostname=
	RancherVersion    string
	BootstrapPassword string
	Prime             bool
	Replicas          int
	AuditLog          bool
	AuditLogLevel     int
	ImageTag          string
	Debug             bool
	// CustomImage, when set, overrides the Rancher server image entirely
	// (e.g. "ghcr.io/felipalds/rancher:fix-58320"). It takes precedence over
	// the Prime/latest image + ImageTag and drives the "Custom Image" upgrade path.
	CustomImage string
	// AgentImage optionally overrides CATTLE_AGENT_IMAGE. When empty and
	// CustomImage is set, it is derived from CustomImage (rancher -> rancher-agent).
	AgentImage string
	// Timeout bounds a single ansible run. Zero uses defaultUpgradeTimeout. It is
	// a backstop against a wedged run, not the failure detector — real failures
	// surface via the ansible exit code (helm is --atomic) and ssh keepalive makes
	// a dead connection return an error instead of hanging.
	Timeout time.Duration
}

// defaultUpgradeTimeout must exceed the helm --atomic --timeout (10m) plus the
// rollout wait (10m) with margin, so it only fires on a genuinely stuck run.
const defaultUpgradeTimeout = 30 * time.Minute

// sshKeepaliveArgs are the SSH options that tear down a dead/stalled connection
// (so it surfaces as an ansible error) instead of blocking forever — the hang
// that left a cluster stuck in "upgrading". They are *appended* to any inherited
// ANSIBLE_SSH_ARGS (see sshArgsEnv), never a replacement.
const sshKeepaliveArgs = "-o ServerAliveInterval=30 -o ServerAliveCountMax=3 -o ConnectTimeout=10"

// defaultSSHArgs mirror ansible's own ANSIBLE_SSH_ARGS default (compression +
// connection multiplexing). They are used only when nothing is inherited, so that
// adding keepalive never silently drops ansible's default behavior.
const defaultSSHArgs = "-C -o ControlMaster=auto -o ControlPersist=60s"

// sshArgsEnv builds the ANSIBLE_SSH_ARGS entry to run ansible with: the inherited
// value (or ansible's default when none is set) with the keepalive options
// appended. Preserving the inherited value keeps a bastion configured via
// ANSIBLE_SSH_ARGS (e.g. "-o ProxyJump=...") working, while still ensuring a dead
// connection returns an error instead of hanging.
func sshArgsEnv() string {
	base := strings.TrimSpace(os.Getenv("ANSIBLE_SSH_ARGS"))
	if base == "" {
		base = defaultSSHArgs
	}
	return "ANSIBLE_SSH_ARGS=" + base + " " + sshKeepaliveArgs
}

// templateData is the struct passed to the Go text/template renderer.
type templateData struct {
	InitIP            string
	SSHUser           string
	SSHPrivateKeyPath string
	Hostname          string
	RancherVersion    string
	BootstrapPassword string
	Prime             bool
	Replicas          int
	AuditLog          bool
	AuditLogLevel     int
	ImageTag          string
	Debug             bool
	Kubeconfig        string
	Kubectl           string

	// Prime image/registry, edition- and version-aware (see internal/rancherimg).
	// RancherImage is the deprecated --set rancherImage value, emitted only when
	// non-empty (<2.16); >=2.16 leaves it blank so the chart's image.repository
	// selects rancher-server. Registry is the systemDefaultRegistry to pin.
	RancherImage string
	Registry     string

	// Custom-image upgrade path (populated when UpgradeConfig.CustomImage is set).
	HasCustomImage  bool   // true when a custom image was supplied
	CustomImageRepo string // image ref without the tag, e.g. "ghcr.io/felipalds/rancher"
	CustomImageTag  string // tag parsed from the custom image ref, e.g. "fix-58320"
	AgentImageRef   string // full CATTLE_AGENT_IMAGE ref to use with a custom image
	ChartRepo       string // Helm chart ref honoring Prime: rancher-prime/rancher or rancher-latest/rancher
}

// splitImageRef splits an image reference into (repo, tag). A colon is treated
// as the tag separator only when it appears in the final path segment, so a
// registry with a port (e.g. "registry:5000/rancher/rancher:tag") is handled.
// If no tag is present, tag is returned empty.
func splitImageRef(ref string) (repo, tag string) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", ""
	}
	lastSeg := ref
	if slash := strings.LastIndex(ref, "/"); slash >= 0 {
		lastSeg = ref[slash+1:]
	}
	if i := strings.LastIndex(lastSeg, ":"); i >= 0 {
		return ref[:len(ref)-len(lastSeg)+i], lastSeg[i+1:]
	}
	return ref, ""
}

// deriveAgentImage returns the rancher-agent image ref for a given rancher
// server image ref. A non-empty override is returned verbatim. Otherwise the
// final path component is mapped to the agent image, preserving the tag:
// both "rancher" (<=2.15) and "rancher-server" (>=2.16) become "rancher-agent";
// any other name gets a "-agent" suffix.
func deriveAgentImage(rancherRef, override string) string {
	if o := strings.TrimSpace(override); o != "" {
		return o
	}
	repo, tag := splitImageRef(rancherRef)
	if repo == "" {
		return ""
	}
	prefix, base := "", repo
	if slash := strings.LastIndex(repo, "/"); slash >= 0 {
		prefix, base = repo[:slash+1], repo[slash+1:]
	}
	switch base {
	case "rancher", "rancher-server":
		base = "rancher-agent"
	default:
		base += "-agent"
	}
	agentRepo := prefix + base
	if tag != "" {
		return agentRepo + ":" + tag
	}
	return agentRepo
}

// Runner executes a Rancher upgrade via Ansible.
type Runner struct {
	Config   UpgradeConfig
	renderer *generator.TemplateRenderer
}

// NewRunner creates a new upgrade runner.
func NewRunner(cfg UpgradeConfig) *Runner {
	return &Runner{
		Config:   cfg,
		renderer: generator.NewTemplateRenderer(),
	}
}

func (r *Runner) templateData() templateData {
	kubeconfig := "/etc/rancher/rke2/rke2.yaml"
	kubectl := "/var/lib/rancher/rke2/bin/kubectl"
	if r.Config.Distribution == "k3s" {
		kubeconfig = "/etc/rancher/k3s/k3s.yaml"
		kubectl = "/usr/local/bin/k3s kubectl"
	}

	chartRepo := "rancher-latest/rancher"
	if r.Config.Prime {
		chartRepo = "rancher-prime/rancher"
	}

	customRepo, customTag := splitImageRef(r.Config.CustomImage)
	hasCustom := customRepo != ""
	agentRef := ""
	if hasCustom {
		agentRef = deriveAgentImage(r.Config.CustomImage, r.Config.AgentImage)
	}

	rancherImage, registry := rancherimg.PrimeHelmImage(r.Config.RancherVersion)

	return templateData{
		InitIP:            r.Config.InitIP,
		SSHUser:           r.Config.SSHUser,
		SSHPrivateKeyPath: r.Config.SSHPrivateKeyPath,
		Hostname:          r.Config.Hostname,
		RancherVersion:    r.Config.RancherVersion,
		BootstrapPassword: r.Config.BootstrapPassword,
		Prime:             r.Config.Prime,
		Replicas:          r.Config.Replicas,
		AuditLog:          r.Config.AuditLog,
		AuditLogLevel:     r.Config.AuditLogLevel,
		ImageTag:          r.Config.ImageTag,
		Debug:             r.Config.Debug,
		Kubeconfig:        kubeconfig,
		Kubectl:           kubectl,

		RancherImage: rancherImage,
		Registry:     registry,

		HasCustomImage:  hasCustom,
		CustomImageRepo: customRepo,
		CustomImageTag:  customTag,
		AgentImageRef:   agentRef,
		ChartRepo:       chartRepo,
	}
}

// Run renders the Ansible templates and executes the upgrade playbook.
// logFile, if non-nil, receives all ansible-playbook stdout/stderr.
func (r *Runner) Run(logFile *os.File) error {
	workDir := filepath.Join("clusters", r.Config.ClusterName, "upgrade")
	if err := os.MkdirAll(workDir, 0755); err != nil {
		return fmt.Errorf("failed to create upgrade work dir: %w", err)
	}

	data := r.templateData()
	templateDir := "internal/upgrade/templates"

	// Render inventory
	invTemplatePath := filepath.Join(templateDir, "upgrade-inventory.ini.tmpl")
	invOutputPath := filepath.Join(workDir, "hosts.ini")
	if err := r.renderer.Render(nil, invTemplatePath, data, invOutputPath); err != nil {
		return fmt.Errorf("failed to render inventory: %w", err)
	}

	// Render playbook
	pbTemplatePath := filepath.Join(templateDir, "upgrade-rancher.yml.tmpl")
	pbOutputPath := filepath.Join(workDir, "upgrade.yml")
	if err := r.renderer.Render(nil, pbTemplatePath, data, pbOutputPath); err != nil {
		return fmt.Errorf("failed to render playbook: %w", err)
	}

	// Run ansible-playbook with ssh keepalive and a timeout backstop.
	timeout := r.Config.Timeout
	if timeout <= 0 {
		timeout = defaultUpgradeTimeout
	}
	env := append(os.Environ(), sshArgsEnv())
	return runManagedCommand(workDir, env, timeout, logFile, "ansible-playbook", "-i", "hosts.ini", "upgrade.yml")
}

// runManagedCommand runs name+args in workDir with its own process group, killing
// the whole group on timeout so an orphaned ssh child dies with the parent. It
// returns a distinct error on timeout versus a non-zero exit.
func runManagedCommand(workDir string, env []string, timeout time.Duration, logFile *os.File, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = workDir
	cmd.Env = env
	if logFile != nil {
		cmd.Stdout = logFile
		cmd.Stderr = logFile
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		// Negative pid signals the whole process group.
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 10 * time.Second

	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("%s timed out after %s (process group killed)", name, timeout)
	}
	if err != nil {
		return fmt.Errorf("%s failed: %w", name, err)
	}
	return nil
}
