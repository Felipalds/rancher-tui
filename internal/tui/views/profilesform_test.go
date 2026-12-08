package views

import (
	"testing"

	"github.com/Felipalds/rancher-tui/internal/config"
	"github.com/stretchr/testify/assert"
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
