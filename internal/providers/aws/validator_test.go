package aws

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func baseAWSConfig() map[string]interface{} {
	return map[string]interface{}{
		"region":            "us-east-1",
		"subnet_id":         "subnet-1",
		"security_group_id": "sg-1",
	}
}

func TestValidate_Auth(t *testing.T) {
	tests := []struct {
		name    string
		extra   map[string]interface{}
		wantErr bool
	}{
		{"access key pair", map[string]interface{}{"access_key": "AKIA", "secret_key": "s"}, false},
		{"sso profile", map[string]interface{}{"profile": "dev-sso"}, false},
		{"profile and keys", map[string]interface{}{"profile": "dev-sso", "access_key": "AKIA", "secret_key": "s"}, true},
		{"access key without secret", map[string]interface{}{"access_key": "AKIA"}, true},
		{"no auth", map[string]interface{}{}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := baseAWSConfig()
			for k, v := range tt.extra {
				cfg[k] = v
			}
			err := Validate(cfg)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
