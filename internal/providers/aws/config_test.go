package aws

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAWSConfig_FromMap_AllFields(t *testing.T) {
	m := map[string]interface{}{
		"access_key":        "AKIA123",
		"secret_key":        "secret",
		"region":            "eu-west-1",
		"subnet_id":         "subnet-abc",
		"security_group_id": "sg-def",
		"ami":               "ami-custom",
		"instance_type":     "m5.2xlarge",
		"root_volume_size":  50,
		"ssh_key_name":      "my-key",
		"node_prefix":       "prod-node",
		"instance_count":    5,
	}

	cfg := &AWSConfig{}
	cfg.FromMap(m)

	assert.Equal(t, "AKIA123", cfg.AccessKey)
	assert.Equal(t, "secret", cfg.SecretKey)
	assert.Equal(t, "eu-west-1", cfg.Region)
	assert.Equal(t, "subnet-abc", cfg.SubnetID)
	assert.Equal(t, "sg-def", cfg.SecurityGroupID)
	assert.Equal(t, "ami-custom", cfg.AMI)
	assert.Equal(t, "m5.2xlarge", cfg.InstanceType)
	assert.Equal(t, 50, cfg.RootVolumeSize)
	assert.Equal(t, "my-key", cfg.SSHKeyName)
	assert.Equal(t, "prod-node", cfg.NodePrefix)
	assert.Equal(t, 5, cfg.InstanceCount)
}

func TestAWSConfig_FromMap_Defaults(t *testing.T) {
	cfg := &AWSConfig{}
	cfg.FromMap(map[string]interface{}{})

	assert.Equal(t, "us-east-1", cfg.Region)
	assert.Equal(t, "t3.xlarge", cfg.InstanceType)
	assert.Equal(t, 20, cfg.RootVolumeSize)
	// No AMI override and no distro -> default distro drives a dynamic lookup.
	assert.Equal(t, "", cfg.AMI)
	assert.Equal(t, DefaultDistroName, cfg.Distro)
	assert.NotEmpty(t, cfg.AMIOwner)
	assert.NotEmpty(t, cfg.AMINamePattern)
	assert.True(t, cfg.UseAMILookup())
	assert.Equal(t, "k8s-node", cfg.NodePrefix)
	assert.Equal(t, 1, cfg.InstanceCount)
}

func TestAWSConfig_ImageResolution(t *testing.T) {
	t.Run("explicit AMI overrides distro lookup", func(t *testing.T) {
		cfg := &AWSConfig{}
		cfg.FromMap(map[string]interface{}{"ami": "ami-override", "distro": "RHEL 9"})
		assert.Equal(t, "ami-override", cfg.AMI)
		assert.False(t, cfg.UseAMILookup())
		assert.Equal(t, `"ami-override"`, cfg.AMIReference())
		// No lookup fields populated when an override is present.
		assert.Empty(t, cfg.AMIOwner)
	})
	t.Run("known distro resolves owner and pattern", func(t *testing.T) {
		cfg := &AWSConfig{}
		cfg.FromMap(map[string]interface{}{"distro": "RHEL 9"})
		assert.Empty(t, cfg.AMI)
		assert.Equal(t, "309956199498", cfg.AMIOwner)
		assert.NotEmpty(t, cfg.AMINamePattern)
		assert.True(t, cfg.UseAMILookup())
		assert.Equal(t, "data.aws_ami.selected.id", cfg.AMIReference())
	})
	t.Run("unknown distro with no AMI yields no lookup", func(t *testing.T) {
		cfg := &AWSConfig{}
		cfg.FromMap(map[string]interface{}{"distro": "Nonexistent OS"})
		assert.False(t, cfg.UseAMILookup())
	})
}

func TestAWSConfig_FromMap_Float64Conversion(t *testing.T) {
	// YAML/JSON unmarshaling often produces float64 for numbers
	m := map[string]interface{}{
		"root_volume_size": float64(100),
		"instance_count":   float64(3),
	}

	cfg := &AWSConfig{}
	cfg.FromMap(m)

	assert.Equal(t, 100, cfg.RootVolumeSize)
	assert.Equal(t, 3, cfg.InstanceCount)
}

func TestAWSConfig_FromMap_IntConversion(t *testing.T) {
	m := map[string]interface{}{
		"root_volume_size": 80,
		"instance_count":   7,
	}

	cfg := &AWSConfig{}
	cfg.FromMap(m)

	assert.Equal(t, 80, cfg.RootVolumeSize)
	assert.Equal(t, 7, cfg.InstanceCount)
}

func TestGetRequiredFields(t *testing.T) {
	fields := GetRequiredFields()

	assert.True(t, len(fields) > 0)

	// Check key required fields exist
	fieldNames := make(map[string]bool)
	for _, f := range fields {
		fieldNames[f.Name] = true
	}
	assert.True(t, fieldNames["access_key"])
	assert.True(t, fieldNames["secret_key"])
	assert.True(t, fieldNames["region"])
	assert.True(t, fieldNames["subnet_id"])
	assert.True(t, fieldNames["security_group_id"])
}

func TestAWSConfig_FromMap_Profile(t *testing.T) {
	cfg := &AWSConfig{}
	cfg.FromMap(map[string]interface{}{"profile": "dev-sso"})

	assert.Equal(t, "dev-sso", cfg.Profile)
	assert.Empty(t, cfg.AccessKey)
	assert.Empty(t, cfg.SecretKey)
}

func TestGetRequiredFields_IncludesProfile(t *testing.T) {
	found := false
	for _, f := range GetRequiredFields() {
		if f.Name == "profile" {
			found = true
			assert.False(t, f.Required)
		}
		if f.Name == "access_key" || f.Name == "secret_key" {
			assert.False(t, f.Required, "%s is optional when a profile is set", f.Name)
		}
	}
	assert.True(t, found, "profile field missing")
}

func TestGetDefaultConfig(t *testing.T) {
	defaults := GetDefaultConfig()

	assert.Equal(t, "us-east-1", defaults["region"])
	assert.Equal(t, "t3.xlarge", defaults["instance_type"])
	assert.Equal(t, 20, defaults["root_volume_size"])
}
