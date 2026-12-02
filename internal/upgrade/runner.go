package upgrade

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Felipalds/rancher-tui/internal/generator"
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
// final path component "rancher" becomes "rancher-agent" (any other name gets a
// "-agent" suffix), preserving the tag.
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
	if base == "rancher" {
		base = "rancher-agent"
	} else {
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

	// Run ansible-playbook
	cmd := exec.Command("ansible-playbook", "-i", "hosts.ini", "upgrade.yml")
	cmd.Dir = workDir
	if logFile != nil {
		cmd.Stdout = logFile
		cmd.Stderr = logFile
	}

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ansible-playbook failed: %w", err)
	}

	return nil
}
