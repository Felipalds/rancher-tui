package cluster

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Felipalds/rancher-tui/internal/config"
	"github.com/Felipalds/rancher-tui/internal/core"
	"github.com/Felipalds/rancher-tui/internal/workflow"
	"gopkg.in/yaml.v3"
)

// clusterSpec is the YAML schema for `rancher-tui create -f <file>.yaml`: a
// top-level cluster name plus the on-disk ClusterConfig sections (provider,
// kubernetes, rancher, ssh, cluster).
type clusterSpec struct {
	Name                 string `yaml:"name"`
	config.ClusterConfig `yaml:",inline"`
}

// loadClusterSpec reads and parses a cluster spec file, returning the cluster
// name and config. It does not touch the registry, config.yaml, or deploy, so it
// is unit-testable without external dependencies.
func loadClusterSpec(path string) (string, *config.ClusterConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", nil, fmt.Errorf("failed to read %s: %w", path, err)
	}

	var spec clusterSpec
	if err := yaml.Unmarshal(data, &spec); err != nil {
		return "", nil, fmt.Errorf("failed to parse %s: %w", path, err)
	}

	name := strings.TrimSpace(spec.Name)
	if name == "" {
		return "", nil, fmt.Errorf("%s: top-level 'name' is required", path)
	}

	cc := spec.ClusterConfig
	return name, &cc, nil
}

// CreateClusterFromFile creates and deploys a cluster from a YAML spec file,
// without the interactive TUI. It validates the spec against the registry before
// provisioning (the same check the TUI deploy relies on), then runs the standard
// ModularRunner pipeline.
func CreateClusterFromFile(path string) error {
	name, clusterCfg, err := loadClusterSpec(path)
	if err != nil {
		return err
	}

	// Validate against registered providers/orchestrators before touching any
	// infrastructure, so a bad spec fails fast with a clear message.
	if err := clusterCfg.ToModernConfig().ValidateWithRegistry(core.GlobalRegistry); err != nil {
		return fmt.Errorf("invalid cluster spec in %s: %w", path, err)
	}

	return createAndDeploy(name, clusterCfg, core.GlobalRegistry)
}

// createAndDeploy persists the cluster entry, runs the deployment pipeline, and
// writes back the final status and infrastructure outputs.
func createAndDeploy(name string, clusterCfg *config.ClusterConfig, registry *core.Registry) error {
	clusterCfg.Status = "creating"
	clusterCfg.BuildDir = filepath.Join("clusters", name)

	// Reject a duplicate and persist the new entry in one locked transaction, so
	// the check-then-add can't race another writer.
	var existsErr error
	if err := config.Mutate(defaultConfigPath, func(cc *config.ClustersConfig) {
		if _, exists := cc.GetCluster(name); exists {
			existsErr = fmt.Errorf("cluster '%s' already exists", name)
			return
		}
		cc.AddCluster(name, clusterCfg)
	}); err != nil {
		return fmt.Errorf("failed to save config: %w", err)
	}
	if existsErr != nil {
		return existsErr
	}

	fmt.Printf("Creating cluster '%s'...\n", name)

	buildDir := filepath.Join("clusters", name)
	if err := os.MkdirAll(buildDir, 0o755); err != nil {
		return fmt.Errorf("failed to create build directory: %w", err)
	}

	modern := clusterCfg.ToModernConfig()
	runner, err := workflow.NewModularRunner(modern, registry)
	if err != nil {
		return fmt.Errorf("failed to create workflow runner: %w", err)
	}
	if err := runner.RunWithBuildDir(context.Background(), buildDir); err != nil {
		clusterCfg.Status = "failed"
		_ = config.Mutate(defaultConfigPath, func(cc *config.ClustersConfig) {
			cc.AddCluster(name, clusterCfg)
		})
		return fmt.Errorf("deployment failed: %w", err)
	}

	// Record infrastructure outputs (best-effort).
	provider, err := registry.GetProvider(modern.GetProviderType())
	if err != nil {
		return fmt.Errorf("failed to get provider: %w", err)
	}
	if outputs, err := provider.GetOutputs(context.Background(), buildDir); err != nil {
		fmt.Printf("Warning: failed to get infrastructure outputs: %v\n", err)
	} else {
		clusterCfg.InstanceIPs = outputs.InstanceIPs
		clusterCfg.InstanceDNS = outputs.InstanceDNSNames
		if len(outputs.InstanceDNSNames) > 0 {
			clusterCfg.RancherURL = fmt.Sprintf("https://%s/dashboard", outputs.InstanceDNSNames[0])
		} else if len(outputs.InstanceIPs) > 0 {
			clusterCfg.RancherURL = fmt.Sprintf("https://%s/dashboard", outputs.InstanceIPs[0])
		}
	}

	clusterCfg.Status = "running"
	if err := config.Mutate(defaultConfigPath, func(cc *config.ClustersConfig) {
		cc.AddCluster(name, clusterCfg)
	}); err != nil {
		return fmt.Errorf("failed to save final config: %w", err)
	}

	fmt.Printf("\n✓ Cluster '%s' created successfully!\n", name)
	if clusterCfg.RancherURL != "" {
		fmt.Printf("Rancher URL: %s\n", clusterCfg.RancherURL)
	}

	return nil
}
