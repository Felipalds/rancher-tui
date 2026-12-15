package credentials

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAWSCredentialValidate(t *testing.T) {
	tests := []struct {
		name    string
		cred    AWSCredential
		wantErr bool
	}{
		{"access key pair", AWSCredential{Name: "a", AccessKey: "AKIA", SecretKey: "s"}, false},
		{"sso profile", AWSCredential{Name: "a", Profile: "dev-sso"}, false},
		{"profile and keys", AWSCredential{Name: "a", Profile: "dev-sso", AccessKey: "AKIA", SecretKey: "s"}, true},
		{"access key without secret", AWSCredential{Name: "a", AccessKey: "AKIA"}, true},
		{"nothing set", AWSCredential{Name: "a"}, true},
		{"missing name", AWSCredential{Profile: "dev-sso"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cred.Validate()
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestAWSCredentialProviderAuth(t *testing.T) {
	t.Run("access key pair", func(t *testing.T) {
		cred := AWSCredential{Name: "a", AccessKey: "AKIA", SecretKey: "s"}
		auth, err := cred.ProviderAuth()
		assert.NoError(t, err)
		assert.Equal(t, map[string]interface{}{"access_key": "AKIA", "secret_key": "s"}, auth)
	})

	t.Run("profile", func(t *testing.T) {
		cred := AWSCredential{Name: "a", Profile: "dev-sso"}
		auth, err := cred.ProviderAuth()
		assert.NoError(t, err)
		assert.Equal(t, map[string]any{"profile": "dev-sso"}, auth)
	})

	t.Run("profile with keys is rejected, not silently trimmed", func(t *testing.T) {
		cred := AWSCredential{Name: "a", Profile: "dev-sso", AccessKey: "AKIA", SecretKey: "s"}
		auth, err := cred.ProviderAuth()
		assert.Error(t, err)
		assert.Nil(t, auth)
	})
}

func TestCloudCredentialsSSOProfileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cloud-credentials.yaml")

	creds := &CloudCredentials{}
	assert.NoError(t, creds.AddAWSCredential(AWSCredential{Name: "dev", Profile: "dev-sso", DefaultRegion: "eu-west-1"}))
	assert.NoError(t, creds.Save(path))

	loaded, err := LoadCredentials(path)
	assert.NoError(t, err)
	got, err := loaded.GetAWSCredential("dev")
	assert.NoError(t, err)
	assert.Equal(t, "dev-sso", got.Profile)
	assert.Empty(t, got.AccessKey)
	assert.Empty(t, got.SecretKey)
}

func TestValidateAuth(t *testing.T) {
	tests := []struct {
		name                       string
		profile, accessKey, secret string
		wantErr                    bool
	}{
		{"profile only", "dev-sso", "", "", false},
		{"key pair", "", "AKIA", "s", false},
		{"profile and keys", "dev-sso", "AKIA", "s", true},
		{"profile and access key only", "dev-sso", "AKIA", "", true},
		{"access key without secret", "", "AKIA", "", true},
		{"secret without access key", "", "", "s", true},
		{"nothing", "", "", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateAuth(tt.profile, tt.accessKey, tt.secret)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
