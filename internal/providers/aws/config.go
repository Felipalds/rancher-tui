package aws

import (
	"strings"

	"github.com/Felipalds/rancher-tui/internal/core"
)

// AWSConfig holds AWS-specific configuration
type AWSConfig struct {
	AccessKey       string
	SecretKey       string
	Profile         string
	Region          string
	SubnetID        string
	SecurityGroupID string
	// AMI, when set, is an explicit image override and wins over Distro. Leave
	// it empty to resolve the image at apply time via a data "aws_ami" lookup.
	AMI string
	// Distro is the selected distribution display name (see distros.go). It
	// drives AMIOwner/AMINamePattern for the dynamic lookup.
	Distro         string
	AMIOwner       string
	AMINamePattern string
	InstanceType   string
	RootVolumeSize int
	SSHKeyName     string
	NodePrefix     string
	InstanceCount  int
}

// profileEscaper turns a profile name into the body of an HCL quoted string,
// including the template sequences HCL would otherwise interpolate.
var profileEscaper = strings.NewReplacer(
	`\`, `\\`,
	`"`, `\"`,
	"\n", `\n`,
	"\r", `\r`,
	"\t", `\t`,
	"${", "$${",
	"%{", "%%{",
)

// ProfileLiteral returns the profile as a quoted HCL string, so a name with
// quotes, backslashes or template sequences cannot change the rendered config.
func (c *AWSConfig) ProfileLiteral() string {
	return `"` + profileEscaper.Replace(c.Profile) + `"`
}

// FromMap creates AWSConfig from a map
func (c *AWSConfig) FromMap(m map[string]interface{}) {
	if v, ok := m["access_key"].(string); ok {
		c.AccessKey = v
	}
	if v, ok := m["secret_key"].(string); ok {
		c.SecretKey = v
	}
	if v, ok := m["profile"].(string); ok {
		c.Profile = v
	}
	if v, ok := m["region"].(string); ok {
		c.Region = v
	}
	if v, ok := m["subnet_id"].(string); ok {
		c.SubnetID = v
	}
	if v, ok := m["security_group_id"].(string); ok {
		c.SecurityGroupID = v
	}
	if v, ok := m["ami"].(string); ok {
		c.AMI = v
	}
	if v, ok := m["distro"].(string); ok {
		c.Distro = v
	}
	if v, ok := m["instance_type"].(string); ok {
		c.InstanceType = v
	}
	if v, ok := m["root_volume_size"].(int); ok {
		c.RootVolumeSize = v
	} else if v, ok := m["root_volume_size"].(float64); ok {
		c.RootVolumeSize = int(v)
	}
	if v, ok := m["ssh_key_name"].(string); ok {
		c.SSHKeyName = v
	}
	if v, ok := m["node_prefix"].(string); ok {
		c.NodePrefix = v
	}
	if v, ok := m["instance_count"].(int); ok {
		c.InstanceCount = v
	} else if v, ok := m["instance_count"].(float64); ok {
		c.InstanceCount = int(v)
	}

	// Apply defaults
	if c.Region == "" {
		c.Region = "us-east-1"
	}
	if c.InstanceType == "" {
		c.InstanceType = "t3.xlarge"
	}
	if c.RootVolumeSize == 0 {
		c.RootVolumeSize = 20
	}
	// Image resolution: an explicit AMI override always wins. Otherwise resolve
	// the image at apply time from the selected distro (defaulting to Ubuntu),
	// populating the owner/name-pattern the data "aws_ami" lookup needs.
	if c.AMI == "" {
		if c.Distro == "" {
			c.Distro = DefaultDistroName
		}
		if d, ok := FindDistro(c.Distro); ok {
			c.AMIOwner = d.Owner
			c.AMINamePattern = d.NamePattern
		}
	}
	if c.NodePrefix == "" {
		c.NodePrefix = "k8s-node"
	}
	if c.InstanceCount == 0 {
		c.InstanceCount = 1
	}
}

// UseAMILookup reports whether the Terraform template should resolve the AMI
// dynamically (true) or use the explicit AMI override (false).
func (c AWSConfig) UseAMILookup() bool {
	return c.AMI == "" && c.AMINamePattern != ""
}

// AMIReference returns the HCL expression for the instance's ami argument:
// the data-source lookup when dynamic, otherwise the quoted override ID.
func (c AWSConfig) AMIReference() string {
	if c.UseAMILookup() {
		return "data.aws_ami.selected.id"
	}
	return `"` + c.AMI + `"`
}

// GetRequiredFields returns the form fields for AWS configuration
func GetRequiredFields() []core.FormField {
	return []core.FormField{
		{
			Name:        "access_key",
			Label:       "AWS Access Key",
			Description: "AWS IAM access key ID",
			Required:    false,
			Type:        "string",
		},
		{
			Name:        "secret_key",
			Label:       "AWS Secret Key",
			Description: "AWS IAM secret access key",
			Required:    false,
			Type:        "string",
		},
		{
			Name:        "profile",
			Label:       "AWS Profile",
			Description: "AWS CLI profile; used instead of access/secret keys",
			Required:    false,
			Type:        "string",
		},
		{
			Name:        "region",
			Label:       "AWS Region",
			Description: "AWS region to deploy resources",
			Required:    true,
			Default:     "us-east-1",
			Type:        "string",
		},
		{
			Name:        "subnet_id",
			Label:       "Subnet ID",
			Description: "VPC subnet ID for instances",
			Required:    true,
			Type:        "string",
		},
		{
			Name:        "security_group_id",
			Label:       "Security Group ID",
			Description: "Security group ID for instances",
			Required:    true,
			Type:        "string",
		},
		{
			Name:        "distro",
			Label:       "OS Distribution",
			Description: "Distribution to launch; its AMI is resolved per-region at apply time",
			Required:    false,
			Default:     DefaultDistroName,
			Type:        "string",
		},
		{
			Name:        "ami",
			Label:       "AMI ID (override)",
			Description: "Optional explicit AMI ID; overrides the distro lookup when set",
			Required:    false,
			Type:        "string",
		},
		{
			Name:        "instance_type",
			Label:       "Instance Type",
			Description: "EC2 instance type",
			Required:    false,
			Default:     "t3.xlarge",
			Type:        "string",
		},
		{
			Name:        "root_volume_size",
			Label:       "Root Volume Size (GB)",
			Description: "Size of the root EBS volume in GB",
			Required:    false,
			Default:     20,
			Type:        "int",
		},
	}
}

// GetDefaultConfig returns default AWS configuration
func GetDefaultConfig() map[string]interface{} {
	return map[string]interface{}{
		"region":           "us-east-1",
		"distro":           DefaultDistroName,
		"instance_type":    "t3.xlarge",
		"root_volume_size": 20,
	}
}
