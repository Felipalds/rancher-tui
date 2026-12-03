package config

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sampleCluster() *ClusterConfig {
	return &ClusterConfig{
		Provider: ProviderSection{
			Type: "aws",
			Config: map[string]interface{}{
				"region":     "us-east-2",
				"access_key": "AKIASECRET",
				"secret_key": "supersecret",
			},
		},
		Kubernetes: KubernetesSection{Distribution: "rke2", Config: map[string]interface{}{"version": "v1.33.7+rke2r1"}},
		Rancher:    RancherSection{Deploy: true, BootstrapPassword: "admin"},
		Cluster:    ClusterSection{InstanceCount: 3, NodePrefix: "node"},
		Status:     "running",
		BuildDir:   "clusters/x",
		RancherURL: "https://x",
		LastError:  "boom",
	}
}

func TestSavedClusters_RoundTripAndCRUD(t *testing.T) {
	path := filepath.Join(t.TempDir(), "saved-clusters.yaml")

	cfg, err := LoadSavedClusters(path)
	require.NoError(t, err)
	assert.False(t, cfg.HasSavedClusters())

	cfg.AddSavedCluster("prod", "my-aws", sampleCluster())
	require.NoError(t, cfg.Save(path))

	reloaded, err := LoadSavedClusters(path)
	require.NoError(t, err)
	assert.True(t, reloaded.HasSavedClusters())
	assert.Equal(t, []string{"prod"}, reloaded.ListSavedClusters())

	sc, err := reloaded.GetSavedCluster("prod")
	require.NoError(t, err)
	assert.Equal(t, "my-aws", sc.CredentialName)
	assert.Equal(t, "aws", sc.Config.Provider.Type)
	assert.Equal(t, "admin", sc.Config.Rancher.BootstrapPassword)

	require.NoError(t, reloaded.DeleteSavedCluster("prod"))
	assert.False(t, reloaded.HasSavedClusters())
	_, err = reloaded.GetSavedCluster("prod")
	assert.Error(t, err)
}

func TestSavedClusters_StripsSecretsAndRuntimeState(t *testing.T) {
	cfg := &SavedClustersConfig{SavedClusters: map[string]*SavedCluster{}}
	original := sampleCluster()
	cfg.AddSavedCluster("prod", "my-aws", original)

	sc, _ := cfg.GetSavedCluster("prod")

	// Secrets must not be persisted.
	_, hasAccess := sc.Config.Provider.Config["access_key"]
	_, hasSecret := sc.Config.Provider.Config["secret_key"]
	assert.False(t, hasAccess, "access_key must be stripped")
	assert.False(t, hasSecret, "secret_key must be stripped")
	assert.Equal(t, "us-east-2", sc.Config.Provider.Config["region"], "non-secret fields kept")

	// Runtime state must be cleared.
	assert.Empty(t, sc.Config.Status)
	assert.Empty(t, sc.Config.BuildDir)
	assert.Empty(t, sc.Config.RancherURL)
	assert.Empty(t, sc.Config.LastError)

	// The original config must be untouched (no mutation of the live cluster).
	assert.Equal(t, "AKIASECRET", original.Provider.Config["access_key"])
	assert.Equal(t, "running", original.Status)
}

func TestUniqueClusterName(t *testing.T) {
	tests := []struct {
		name  string
		base  string
		taken []string
		want  string
	}{
		{"free name used as-is", "prod", nil, "prod"},
		{"first collision suffixes 2", "prod", []string{"prod"}, "prod-2"},
		{"skips taken suffixes", "prod", []string{"prod", "prod-2", "prod-3"}, "prod-4"},
		{"unrelated names ignored", "dev", []string{"prod", "prod-2"}, "dev"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, UniqueClusterName(tt.base, tt.taken))
		})
	}
}
