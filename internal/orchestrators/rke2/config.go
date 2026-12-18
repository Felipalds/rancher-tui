package rke2

import (
	"fmt"
	"strings"

	"github.com/Felipalds/rancher-tui/internal/core"
	"github.com/Felipalds/rancher-tui/internal/rancherimg"
)

// RKE2Config holds RKE2-specific configuration
type RKE2Config struct {
	RKE2Version       string
	RancherVersion    string
	DeployRancher     bool
	RancherPrime      bool
	BootstrapPassword string
	ImageTag          string
	Debug             bool
	CNI               string
	NodeCount         int
	InitTasks         string
	JoinTasks         string
	AddonTasks        string
}

const (
	defaultVersion           = "v1.33.7+rke2r1"
	defaultRancherVersion    = "2.10.2"
	defaultBootstrapPassword = "admin"
	defaultCNI               = "canal"
)

// CNIPlugins are the primary CNI plugins RKE2 bundles and that can be chosen
// at install time. RKE2 does not support changing the CNI on a running cluster.
var CNIPlugins = []string{"canal", "calico", "cilium", "flannel"}

// ValidateCNI returns an error when cni is not a CNI plugin RKE2 bundles.
// An empty value means the default (canal).
func ValidateCNI(cni string) error {
	if cni == "" {
		return nil
	}
	for _, p := range CNIPlugins {
		if cni == p {
			return nil
		}
	}
	return fmt.Errorf("unsupported CNI %q: must be one of %s", cni, strings.Join(CNIPlugins, ", "))
}

// PrimeRancherImage returns the value for the deprecated --set rancherImage flag
// in the Prime install path, or "" when it must be omitted (>=2.16, where the
// chart's image.repository selects rancher-server). Consumed by the playbook
// template as the ansible var rancher_image.
func (c *RKE2Config) PrimeRancherImage() string {
	img, _ := rancherimg.PrimeHelmImage(c.RancherVersion)
	return img
}

// PrimeRegistry returns the systemDefaultRegistry for the Prime install path.
// Consumed by the playbook template as the ansible var rancher_registry.
func (c *RKE2Config) PrimeRegistry() string {
	_, reg := rancherimg.PrimeHelmImage(c.RancherVersion)
	return reg
}

// FromMap creates RKE2Config from a map
func (c *RKE2Config) FromMap(m map[string]interface{}) {
	if v, ok := m["rke2_version"].(string); ok && v != "" {
		c.RKE2Version = v
	}
	// Older builds stored the Kubernetes version under the generic "version"
	// key. Honour it instead of silently deploying the default.
	if c.RKE2Version == "" {
		if v, ok := m["version"].(string); ok && v != "" {
			c.RKE2Version = v
		}
	}
	if v, ok := m["rancher_version"].(string); ok {
		c.RancherVersion = v
	}
	if v, ok := m["deploy_rancher"].(bool); ok {
		c.DeployRancher = v
	}
	if v, ok := m["rancher_prime"].(bool); ok {
		c.RancherPrime = v
	}
	if v, ok := m["rancher_bootstrap_password"].(string); ok {
		c.BootstrapPassword = v
	}
	if v, ok := m["rancher_image_tag"].(string); ok {
		c.ImageTag = v
	}
	if v, ok := m["rancher_debug"].(bool); ok {
		c.Debug = v
	}
	if v, ok := m["cni"].(string); ok && v != "" {
		c.CNI = v
	}
	switch v := m["instance_count"].(type) {
	case int:
		c.NodeCount = v
	case float64:
		c.NodeCount = int(v)
	}

	// Apply defaults
	if c.RKE2Version == "" {
		c.RKE2Version = defaultVersion
	}
	if c.CNI == "" {
		c.CNI = defaultCNI
	}
	if c.RancherVersion == "" {
		c.RancherVersion = defaultRancherVersion
	}
	if c.BootstrapPassword == "" {
		c.BootstrapPassword = defaultBootstrapPassword
	}
	// Default to deploying Rancher if not explicitly set
	if _, ok := m["deploy_rancher"]; !ok {
		c.DeployRancher = true
	}
}

// GetRequiredFields returns the form fields for RKE2 configuration
func GetRequiredFields() []core.FormField {
	return []core.FormField{
		{
			Name:        "rke2_version",
			Label:       "RKE2 Version",
			Description: "Version of RKE2 to install",
			Required:    false,
			Default:     defaultVersion,
			Type:        "string",
		},
		{
			Name:        "rancher_version",
			Label:       "Rancher Version",
			Description: "Version of Rancher to deploy",
			Required:    false,
			Default:     defaultRancherVersion,
			Type:        "string",
		},
		{
			Name:        "deploy_rancher",
			Label:       "Deploy Rancher",
			Description: "Whether to deploy Rancher management server",
			Required:    false,
			Default:     true,
			Type:        "bool",
		},
	}
}

// GetDefaultConfig returns default RKE2 configuration
func GetDefaultConfig() map[string]interface{} {
	return map[string]interface{}{
		"rke2_version":    defaultVersion,
		"rancher_version": defaultRancherVersion,
		"deploy_rancher":  true,
	}
}
