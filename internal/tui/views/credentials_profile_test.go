package views

import (
	"testing"

	"github.com/Felipalds/rancher-tui/internal/config"
	"github.com/Felipalds/rancher-tui/internal/credentials"
	"github.com/stretchr/testify/assert"
)

func TestCredentialsForm_HasProfileField(t *testing.T) {
	m := NewCredentialsFormModel()
	assert.Len(t, m.inputs, 5)
	assert.Contains(t, m.View(), "AWS Profile:")
}

func TestCredentialsForm_SaveProfileCredential(t *testing.T) {
	t.Chdir(t.TempDir())

	m := NewCredentialsFormModel()
	m.inputs[0].SetValue("dev")
	m.inputs[3].SetValue("dev-sso")
	m.inputs[4].SetValue("eu-west-1")

	msg, ok := m.saveCredential()().(credentialSavedMsg)
	assert.True(t, ok)
	assert.NoError(t, msg.err)

	creds, err := credentials.LoadCredentials("cloud-credentials.yaml")
	assert.NoError(t, err)
	cred, err := creds.GetAWSCredential("dev")
	assert.NoError(t, err)
	assert.Equal(t, "dev-sso", cred.Profile)
	assert.Equal(t, "eu-west-1", cred.DefaultRegion)
	assert.Empty(t, cred.AccessKey)
	assert.Empty(t, cred.SecretKey)
}

func TestCredentialsForm_SaveRejectsProfileWithKeys(t *testing.T) {
	t.Chdir(t.TempDir())

	m := NewCredentialsFormModel()
	m.inputs[0].SetValue("dev")
	m.inputs[1].SetValue("AKIA")
	m.inputs[2].SetValue("secret")
	m.inputs[3].SetValue("dev-sso")

	msg := m.saveCredential()().(credentialSavedMsg)
	assert.Error(t, msg.err)
}

func TestCredentialsForm_EditLoadsProfile(t *testing.T) {
	m := NewCredentialsFormModel()
	m, _ = m.Update(credentialLoadedForEditMsg{credential: credentials.AWSCredential{
		Name:          "dev",
		Profile:       "dev-sso",
		DefaultRegion: "eu-west-1",
	}})

	assert.Equal(t, "dev", m.inputs[0].Value())
	assert.Empty(t, m.inputs[1].Value())
	assert.Empty(t, m.inputs[2].Value())
	assert.Equal(t, "dev-sso", m.inputs[3].Value())
	assert.Equal(t, "eu-west-1", m.inputs[4].Value())
}

func TestToClusterConfig_InjectsAuth(t *testing.T) {
	p := cloudClusterParams{provider: "aws", region: "eu-west-1", subnet: "subnet-1", securityGroup: "sg-1"}

	t.Run("profile", func(t *testing.T) {
		cfg := p.toClusterConfig(map[string]interface{}{"profile": "dev-sso"})
		assert.Equal(t, "dev-sso", cfg.Provider.Config["profile"])
		assert.NotContains(t, cfg.Provider.Config, "access_key")
		assert.NotContains(t, cfg.Provider.Config, "secret_key")
		assert.Equal(t, "eu-west-1", cfg.Provider.Config["region"])
	})

	t.Run("saved cluster carries no auth", func(t *testing.T) {
		cfg := p.toClusterConfig(nil)
		assert.NotContains(t, cfg.Provider.Config, "profile")
		assert.NotContains(t, cfg.Provider.Config, "access_key")
		assert.NotContains(t, cfg.Provider.Config, "secret_key")
	})
}

func TestCloneClusterForDeploy_ReplacesAuth(t *testing.T) {
	src := &config.ClusterConfig{
		Provider: config.ProviderSection{Config: map[string]interface{}{
			"region":     "eu-west-1",
			"profile":    "stale",
			"access_key": "stale",
		}},
	}

	t.Run("profile replaces stale keys", func(t *testing.T) {
		clone := cloneClusterForDeploy(src, map[string]interface{}{"profile": "dev-sso"})
		assert.Equal(t, "dev-sso", clone.Provider.Config["profile"])
		assert.NotContains(t, clone.Provider.Config, "access_key")
		assert.Equal(t, "creating", clone.Status)
	})

	t.Run("keys replace stale profile", func(t *testing.T) {
		clone := cloneClusterForDeploy(src, map[string]interface{}{"access_key": "AKIA", "secret_key": "s"})
		assert.Equal(t, "AKIA", clone.Provider.Config["access_key"])
		assert.NotContains(t, clone.Provider.Config, "profile")
	})

	t.Run("source is not mutated", func(t *testing.T) {
		cloneClusterForDeploy(src, map[string]interface{}{"profile": "dev-sso"})
		assert.Equal(t, "stale", src.Provider.Config["profile"])
		assert.Equal(t, "stale", src.Provider.Config["access_key"])
	})
}
