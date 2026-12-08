package config

import (
	"fmt"
	"os"
	"sort"
	"time"

	"gopkg.in/yaml.v3"
)

// SavedClustersConfig is the saved-clusters.yaml file: complete, one-click
// re-deployable cluster definitions, keyed by a user-chosen name. It is distinct
// from ProfilesConfig — a profile is a reusable slice of AWS infra fields, while
// a saved cluster is the entire configuration needed to deploy.
type SavedClustersConfig struct {
	SavedClusters map[string]*SavedCluster `yaml:"saved_clusters"`
}

// SavedCluster is a full cluster configuration the user chose to keep for
// re-deployment. Cloud credentials are NOT stored inline: CredentialName
// references an entry in cloud-credentials.yaml, resolved at deploy time, so
// secrets are never duplicated into this file.
type SavedCluster struct {
	Name           string         `yaml:"name"`
	CredentialName string         `yaml:"credential_name,omitempty"`
	Config         *ClusterConfig `yaml:"config"`
	SavedAt        time.Time      `yaml:"saved_at,omitempty"`
}

// LoadSavedClusters reads saved-clusters.yaml, returning an empty (non-nil)
// config when the file does not exist yet.
func LoadSavedClusters(path string) (*SavedClustersConfig, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return &SavedClustersConfig{SavedClusters: make(map[string]*SavedCluster)}, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read saved clusters file: %w", err)
	}

	var cfg SavedClustersConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse saved clusters file: %w", err)
	}
	if cfg.SavedClusters == nil {
		cfg.SavedClusters = make(map[string]*SavedCluster)
	}
	return &cfg, nil
}

// Save writes saved clusters to file with 0600 permissions.
func (s *SavedClustersConfig) Save(path string) error {
	data, err := yaml.Marshal(s)
	if err != nil {
		return fmt.Errorf("failed to marshal saved clusters: %w", err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("failed to write saved clusters file: %w", err)
	}
	return nil
}

// AddSavedCluster stores (or replaces) a saved cluster under name. The given
// ClusterConfig is sanitized first: cloud-credential secrets and all runtime
// state (status, IPs, build dir, timestamps, …) are stripped so only the
// reusable definition is persisted.
func (s *SavedClustersConfig) AddSavedCluster(name, credentialName string, cfg *ClusterConfig) {
	if s.SavedClusters == nil {
		s.SavedClusters = make(map[string]*SavedCluster)
	}
	s.SavedClusters[name] = &SavedCluster{
		Name:           name,
		CredentialName: credentialName,
		Config:         sanitizeForSave(cfg),
		SavedAt:        time.Now(),
	}
}

// GetSavedCluster retrieves a saved cluster by name.
func (s *SavedClustersConfig) GetSavedCluster(name string) (*SavedCluster, error) {
	sc, ok := s.SavedClusters[name]
	if !ok {
		return nil, fmt.Errorf("saved cluster '%s' not found", name)
	}
	return sc, nil
}

// DeleteSavedCluster removes a saved cluster.
func (s *SavedClustersConfig) DeleteSavedCluster(name string) error {
	if _, ok := s.SavedClusters[name]; !ok {
		return fmt.Errorf("saved cluster '%s' not found", name)
	}
	delete(s.SavedClusters, name)
	return nil
}

// ListSavedClusters returns all saved cluster names, sorted.
func (s *SavedClustersConfig) ListSavedClusters() []string {
	names := make([]string, 0, len(s.SavedClusters))
	for name := range s.SavedClusters {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// HasSavedClusters reports whether any saved clusters exist.
func (s *SavedClustersConfig) HasSavedClusters() bool {
	return len(s.SavedClusters) > 0
}

// sanitizeForSave returns a deep-ish copy of cfg with cloud-credential secrets
// and all runtime/deployment state removed, leaving only the reusable
// definition. The original is never mutated.
func sanitizeForSave(cfg *ClusterConfig) *ClusterConfig {
	if cfg == nil {
		return nil
	}
	clone := *cfg

	// Drop runtime/deployment state — a saved cluster is a template, not a run.
	clone.Status = ""
	clone.BuildDir = ""
	clone.InstanceIPs = nil
	clone.InstanceDNS = nil
	clone.RancherURL = ""
	clone.LastError = ""
	clone.CreatedAt = time.Time{}
	clone.UpdatedAt = time.Time{}

	// Copy the provider config without the resolved credential auth, which is
	// re-resolved from CredentialName at deploy time.
	clone.Provider.Config = copyWithout(cfg.Provider.Config, "access_key", "secret_key", "profile")
	clone.Kubernetes.Config = copyMap(cfg.Kubernetes.Config)
	return &clone
}

// copyMap returns a shallow copy of m (nil-safe).
func copyMap(m map[string]interface{}) map[string]interface{} {
	if m == nil {
		return nil
	}
	out := make(map[string]interface{}, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// copyWithout returns a shallow copy of m omitting the given keys (nil-safe).
func copyWithout(m map[string]interface{}, omit ...string) map[string]interface{} {
	out := copyMap(m)
	for _, k := range omit {
		delete(out, k)
	}
	return out
}

// UniqueClusterName returns base if it is not in taken, otherwise the first
// "base-N" (N starting at 2) that is free. Used to auto-name one-click deploys
// from saved clusters so repeated creates never collide.
func UniqueClusterName(base string, taken []string) string {
	set := make(map[string]bool, len(taken))
	for _, t := range taken {
		set[t] = true
	}
	if !set[base] {
		return base
	}
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s-%d", base, n)
		if !set[candidate] {
			return candidate
		}
	}
}
