package aws

import (
	"fmt"
)

// Validate validates AWS-specific configuration
func Validate(config map[string]interface{}) error {
	// Required fields
	requiredFields := []string{
		"region",
		"subnet_id",
		"security_group_id",
	}

	for _, field := range requiredFields {
		if v, ok := config[field].(string); !ok || v == "" {
			return fmt.Errorf("AWS config: '%s' is required", field)
		}
	}

	// Authenticate with either an SSO profile or an access key pair.
	profile, _ := config["profile"].(string)
	accessKey, _ := config["access_key"].(string)
	secretKey, _ := config["secret_key"].(string)
	if profile != "" {
		if accessKey != "" || secretKey != "" {
			return fmt.Errorf("AWS config: 'profile' and 'access_key'/'secret_key' are mutually exclusive")
		}
	} else if accessKey == "" || secretKey == "" {
		return fmt.Errorf("AWS config: 'access_key' and 'secret_key' are required unless 'profile' is set")
	}

	// Validate instance count if present
	if count, ok := config["instance_count"].(float64); ok {
		if count < 1 {
			return fmt.Errorf("AWS config: instance_count must be at least 1")
		}
	}

	// Validate root volume size if present
	if size, ok := config["root_volume_size"].(float64); ok {
		if size < 8 {
			return fmt.Errorf("AWS config: root_volume_size must be at least 8 GB")
		}
	}

	return nil
}
