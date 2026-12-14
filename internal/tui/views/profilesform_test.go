package views

import (
	"os"
	"testing"

	"github.com/Felipalds/rancher-tui/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPreserveProfileCNI_KeepsStoredCNIOnEdit(t *testing.T) {
	profiles := &config.ProfilesConfig{Profiles: make(map[string]*config.Profile)}
	profiles.AddProfile("prod", &config.Profile{Region: "us-east-1", CNI: "cilium"})

	edited := &config.Profile{Name: "prod", Region: "us-west-2"}
	preserveProfileCNI(profiles, "prod", edited)

	assert.Equal(t, "cilium", edited.CNI)
}

func TestPreserveProfileCNI_NewProfileHasNoCNI(t *testing.T) {
	profiles := &config.ProfilesConfig{Profiles: make(map[string]*config.Profile)}

	created := &config.Profile{Name: "new", Region: "us-east-1"}
	preserveProfileCNI(profiles, "new", created)

	assert.Empty(t, created.CNI)
}

func TestSaveProfile_RenameKeepsCNI(t *testing.T) {
	dir := t.TempDir()
	wd, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(dir))
	t.Cleanup(func() { _ = os.Chdir(wd) })

	seed := &config.ProfilesConfig{Profiles: make(map[string]*config.Profile)}
	seed.AddProfile("old", &config.Profile{Region: "us-east-1", CNI: "cilium"})
	require.NoError(t, seed.Save("profiles.yaml"))

	m := NewProfilesFormModel()
	m.SetEditMode("old")
	m.inputs[0].SetValue("new")

	msg := m.saveProfile()().(profileSavedMsg)
	require.NoError(t, msg.err)

	loaded, err := config.LoadProfiles("profiles.yaml")
	require.NoError(t, err)
	got, err := loaded.GetProfile("new")
	require.NoError(t, err)
	assert.Equal(t, "cilium", got.CNI)
}
