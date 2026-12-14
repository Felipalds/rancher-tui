package workflow

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Felipalds/rancher-tui/internal/config"
	"github.com/Felipalds/rancher-tui/internal/core"
	"github.com/Felipalds/rancher-tui/internal/utils"
	"go.uber.org/zap"
)

// ModularRunner creates a new workflow runner with the modular architecture
type ModularRunner struct {
	Config       *config.Config
	Registry     *core.Registry
	Logger       *zap.Logger
	Provider     core.Provider
	Orchestrator core.Orchestrator
	// Out receives the live, streamed output of shelled-out commands (tofu,
	// ansible-playbook). When nil, runCommand resolves os.Stdout at call time so
	// it follows the pipe the TUI swaps in during a deploy (do NOT snapshot
	// os.Stdout at construction — that captures the real terminal and corrupts the
	// Bubbletea UI). Set explicitly in tests to assert streaming behavior.
	Out io.Writer
}

// NewModularRunner creates a new runner from configuration
func NewModularRunner(cfg *config.Config, registry *core.Registry) (*ModularRunner, error) {
	logger, err := utils.InitLogger()
	if err != nil {
		return nil, fmt.Errorf("failed to init logger: %w", err)
	}

	// Get provider
	provider, err := registry.GetProvider(cfg.GetProviderType())
	if err != nil {
		return nil, fmt.Errorf("failed to get provider: %w", err)
	}

	// Get orchestrator
	orchestrator, err := registry.GetOrchestrator(cfg.GetOrchestratorType())
	if err != nil {
		return nil, fmt.Errorf("failed to get orchestrator: %w", err)
	}

	return &ModularRunner{
		Config:       cfg,
		Registry:     registry,
		Logger:       logger,
		Provider:     provider,
		Orchestrator: orchestrator,
		// Out is intentionally left nil: runCommand resolves os.Stdout at call
		// time so it picks up the pipe that the TUI swaps in during a deploy
		// (runDeploymentWithLogging). Snapshotting os.Stdout here would capture the
		// real terminal and paint command output on top of the Bubbletea UI.
	}, nil
}

// Run executes the deployment workflow
func (r *ModularRunner) Run(ctx context.Context) error {
	return r.RunWithBuildDir(ctx, "build")
}

// RunWithBuildDir executes the deployment workflow with a custom build directory.
// The context cancels the whole deploy: the running tofu/ssh/ansible process is
// signalled and the pipeline returns ctx.Err() so callers can mark the deploy
// aborted (used by delete-while-deploying and the explicit abort action).
func (r *ModularRunner) RunWithBuildDir(ctx context.Context, buildDir string) error {

	// Ensure build directory exists
	if err := os.MkdirAll(buildDir, 0755); err != nil {
		return err
	}

	// Validate the orchestrator config before any infrastructure is touched, so
	// an unsupported value (e.g. CNI) fails here instead of after provisioning.
	if err := r.Orchestrator.Validate(r.mergeOrchestratorConfig()); err != nil {
		return fmt.Errorf("orchestrator validation failed: %w", err)
	}

	// Merge common config with provider config
	providerConfig := r.mergeProviderConfig()

	// Preflight: validate provider prerequisites/config before doing any work,
	// so missing tooling (e.g. libvirt) fails fast with a clear message.
	if err := r.Provider.Validate(providerConfig); err != nil {
		return fmt.Errorf("provider validation failed: %w", err)
	}

	// Step 1: Generate infrastructure code
	fmt.Printf("Generating %s infrastructure configuration...\n", r.Provider.Name())

	if err := r.Provider.GenerateInfrastructure(ctx, providerConfig, buildDir); err != nil {
		return fmt.Errorf("failed to generate infrastructure: %w", err)
	}

	// Custom apply path: providers that do not fit the OpenTofu pipeline (e.g.
	// Vagrant/Harvester's two-phase PXE boot) implement ProviderWithCustomApply.
	// We still let the orchestrator render its playbook + inventory first, then
	// hand the apply phase to the provider and skip the standard steps 2-8.
	if cap, ok := r.Provider.(core.ProviderWithCustomApply); ok {
		return r.runCustomApply(ctx, cap, providerConfig, buildDir)
	}

	// Step 2: Initialize infrastructure tool (Terraform/Tofu)
	fmt.Println("Initializing OpenTofu...")
	if err := r.runCommand(ctx, "tofu", []string{"init"}, buildDir); err != nil {
		return err
	}

	// Step 3: Apply infrastructure. -lock-timeout lets a brief, legitimately-held
	// state lock clear instead of failing instantly.
	fmt.Println("Applying OpenTofu plan (this may take a while)...")
	if err := r.runCommand(ctx, "tofu", []string{"apply", "-auto-approve", "-lock-timeout=120s"}, buildDir); err != nil {
		return err
	}

	// Step 4: Get infrastructure outputs
	fmt.Println("Fetching instance information...")
	outputs, err := r.Provider.GetOutputs(ctx, buildDir)
	if err != nil {
		return fmt.Errorf("failed to get infrastructure outputs: %w", err)
	}

	if len(outputs.InstanceIPs) == 0 {
		return fmt.Errorf("no instances created")
	}

	fmt.Printf("Created %d instance(s):\n", len(outputs.InstanceIPs))
	for i := range outputs.InstanceIPs {
		dns := ""
		if i < len(outputs.InstanceDNSNames) {
			dns = outputs.InstanceDNSNames[i]
		}
		fmt.Printf("  [%d] IP: %s, DNS: %s\n", i+1, outputs.InstanceIPs[i], dns)
	}

	// Step 5: Generate orchestrator playbook
	fmt.Printf("Generating %s playbook...\n", r.Orchestrator.Name())

	// Merge common config with orchestrator config
	orchestratorConfig := r.mergeOrchestratorConfig()

	if err := r.Orchestrator.GeneratePlaybook(ctx, orchestratorConfig, buildDir); err != nil {
		return fmt.Errorf("failed to generate playbook: %w", err)
	}

	// Step 6: Generate inventory
	fmt.Println("Generating inventory...")
	if err := r.Orchestrator.GenerateInventory(ctx, outputs, orchestratorConfig, buildDir); err != nil {
		return fmt.Errorf("failed to generate inventory: %w", err)
	}

	// Step 7: Wait for SSH
	fmt.Println("Waiting for SSH to be available on all instances...")
	if err := r.waitForSSH(ctx, outputs.InstanceIPs); err != nil {
		return fmt.Errorf("failed waiting for SSH: %w", err)
	}

	// Step 8: Run playbook
	fmt.Println("Running Ansible Playbook...")
	if err := r.runCommand(ctx, "ansible-playbook", []string{"-i", "hosts.ini", "site.yml"}, buildDir); err != nil {
		return err
	}

	// Step 9: Display success message
	r.displaySuccess(outputs)

	return nil
}

// runCustomApply drives the deployment for providers that implement
// ProviderWithCustomApply (e.g. Vagrant/Harvester). The orchestrator still owns
// the playbook + inventory generation; the provider owns the actual apply.
func (r *ModularRunner) runCustomApply(ctx context.Context, provider core.ProviderWithCustomApply, providerConfig map[string]interface{}, buildDir string) error {
	orchestratorConfig := r.mergeOrchestratorConfig()

	// Bridge the cluster VIP from the orchestrator config into the provider
	// config so CustomApply can poll it for cluster readiness.
	if vip, ok := orchestratorConfig["vip"]; ok {
		providerConfig["vip"] = vip
	}

	// Planned outputs are derived from config (deterministic/static IPs) so the
	// inventory can be rendered before any VM is booted.
	planned, err := provider.PlannedOutputs(providerConfig)
	if err != nil {
		return fmt.Errorf("failed to plan outputs: %w", err)
	}

	// Generate the orchestrator playbook (e.g. PXE server setup).
	fmt.Printf("Generating %s playbook...\n", r.Orchestrator.Name())
	if err := r.Orchestrator.GeneratePlaybook(ctx, orchestratorConfig, buildDir); err != nil {
		return fmt.Errorf("failed to generate playbook: %w", err)
	}

	// Generate the inventory from the planned outputs.
	fmt.Println("Generating inventory...")
	if err := r.Orchestrator.GenerateInventory(ctx, planned, orchestratorConfig, buildDir); err != nil {
		return fmt.Errorf("failed to generate inventory: %w", err)
	}

	// Hand the apply phase to the provider (two-phase libvirt boot + PXE install).
	fmt.Printf("Applying %s infrastructure (this may take a while)...\n", r.Provider.Name())
	outputs, err := provider.CustomApply(ctx, providerConfig, buildDir, os.Stdout)
	if err != nil {
		return fmt.Errorf("custom apply failed: %w", err)
	}

	if len(outputs.InstanceIPs) == 0 {
		return fmt.Errorf("no instances created")
	}

	r.displaySuccess(outputs)
	return nil
}

// mergeProviderConfig merges common config with provider-specific config
func (r *ModularRunner) mergeProviderConfig() map[string]interface{} {
	merged := make(map[string]interface{})

	// Copy provider config
	for k, v := range r.Config.ProviderConfig {
		merged[k] = v
	}

	// Add common fields
	merged["cluster_name"] = r.Config.ClusterName
	merged["ssh_key_name"] = r.Config.SSHKeyName
	merged["node_prefix"] = r.Config.NodePrefix
	merged["instance_count"] = r.Config.InstanceCount

	return merged
}

// mergeOrchestratorConfig merges common config with orchestrator-specific config
func (r *ModularRunner) mergeOrchestratorConfig() map[string]interface{} {
	merged := make(map[string]interface{})

	// Copy orchestrator config
	for k, v := range r.Config.OrchestratorConfig {
		merged[k] = v
	}

	// Add common fields
	merged["cluster_name"] = r.Config.ClusterName
	merged["node_prefix"] = r.Config.NodePrefix
	merged["instance_count"] = r.Config.InstanceCount
	merged["ssh_private_key_path"] = r.Config.SSHPrivateKeyPath
	merged["ssh_user"] = r.Config.SSHUser

	return merged
}

// runCommand executes a command
func (r *ModularRunner) runCommand(ctx context.Context, name string, args []string, dir string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	// On cancel, signal the process (SIGINT) rather than SIGKILL so tofu can
	// release its state lock and ansible can exit cleanly; escalate to kill if
	// it doesn't stop within the grace window.
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 30 * time.Second

	// Ask ansible/python to flush line-by-line so the long, otherwise-silent
	// Ansible phase (RKE2 + Rancher install, several minutes) streams to the live
	// log instead of appearing frozen until the process exits. Deliberately do NOT
	// force color: the output is captured into a file and re-rendered by the TUI's
	// own styler, so injected ANSI escapes would corrupt the log panel layout.
	cmd.Env = append(os.Environ(), "PYTHONUNBUFFERED=1")

	// Stream output live to r.Out (the TUI captures os.Stdout into the per-cluster
	// log) while also teeing into a buffer for the on-failure error dump. Using a
	// MultiWriter instead of CombinedOutput() is what makes the phase visible as
	// it runs rather than only after it finishes.
	out := r.Out
	if out == nil {
		out = os.Stdout
	}
	var buf bytes.Buffer
	sink := io.MultiWriter(out, &buf)
	cmd.Stdout = sink
	cmd.Stderr = sink

	err := cmd.Run()
	output := buf.Bytes()
	outputStr := buf.String()

	r.Logger.Info("Executed command",
		zap.String("command", name),
		zap.Strings("args", args),
		zap.String("output", outputStr),
	)

	if err != nil {
		r.Logger.Error("Command failed",
			zap.Error(err),
			zap.String("command", name),
			zap.Strings("args", args),
		)

		os.MkdirAll("logs", 0755)
		errorFile := filepath.Join("logs", fmt.Sprintf("%s_error.log", name))
		os.WriteFile(errorFile, output, 0644)

		return &CommandError{
			Command: name,
			Args:    args,
			Output:  outputStr,
			Err:     err,
		}
	}

	return nil
}

// waitForSSH waits for SSH to be available on all instances. Preflights the
// key file so a missing/typo'd path fails immediately with a clear message
// instead of after 5 minutes of opaque retries, and surfaces the actual ssh
// stderr on the first/last attempts so the user can debug auth failures.
func (r *ModularRunner) waitForSSH(ctx context.Context, ips []string) error {
	maxRetries := 30
	retryDelay := 10

	keyPath, err := config.ExpandPath(r.Config.SSHPrivateKeyPath)
	if err != nil {
		return fmt.Errorf("ssh_private_key_path %q: %w", r.Config.SSHPrivateKeyPath, err)
	}
	if _, err := os.Stat(keyPath); err != nil {
		return fmt.Errorf("ssh key not found at %q (expanded from %q): %w",
			keyPath, r.Config.SSHPrivateKeyPath, err)
	}

	// Probe every node concurrently: one unreachable node (e.g. a bad instance or
	// a security group blocking port 22) no longer blocks the others for minutes.
	var wg sync.WaitGroup
	errs := make([]error, len(ips))
	for i, ip := range ips {
		wg.Add(1)
		go func(i int, ip string) {
			defer wg.Done()
			errs[i] = r.waitForSSHNode(ctx, keyPath, ip, i, len(ips), maxRetries, retryDelay)
		}(i, ip)
	}
	wg.Wait()

	if ctx.Err() != nil {
		return ctx.Err()
	}

	var unreachable []string
	for i, err := range errs {
		if err != nil {
			unreachable = append(unreachable, ips[i])
		}
	}
	if len(unreachable) > 0 {
		return fmt.Errorf("SSH never became available on %d/%d node(s): %s",
			len(unreachable), len(ips), strings.Join(unreachable, ", "))
	}

	fmt.Println("✓ All instances are ready for provisioning")
	return nil
}

// waitForSSHNode polls a single node until SSH answers, the retries run out, or
// the context is cancelled. Returns nil once reachable.
func (r *ModularRunner) waitForSSHNode(ctx context.Context, keyPath, ip string, idx, total, maxRetries, retryDelay int) error {
	fmt.Printf("  [%d/%d] Waiting for SSH on %s...\n", idx+1, total, ip)

	for retry := 0; retry < maxRetries; retry++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		cmd := exec.CommandContext(ctx, "ssh",
			"-o", "StrictHostKeyChecking=no",
			"-o", "UserKnownHostsFile=/dev/null",
			"-o", "ConnectTimeout=5",
			"-o", "BatchMode=yes",
			"-i", keyPath,
			fmt.Sprintf("%s@%s", r.Config.SSHUser, ip),
			"echo 'SSH Ready'",
		)

		output, err := cmd.CombinedOutput()
		if err == nil && strings.Contains(string(output), "SSH Ready") {
			fmt.Printf("  [%d/%d] ✓ SSH ready on %s\n", idx+1, total, ip)
			return nil
		}

		if retry < maxRetries-1 {
			fmt.Printf("  [%d/%d] SSH not ready on %s, retrying in %ds (attempt %d/%d)\n",
				idx+1, total, ip, retryDelay, retry+1, maxRetries)
			// Surface the underlying ssh output on the first attempt and every 5th
			// retry (wrong user, missing key, permission denied, timed out, …).
			if retry == 0 || retry%5 == 4 {
				if trimmed := strings.TrimSpace(string(output)); trimmed != "" {
					fmt.Printf("      ssh: %s\n", firstNonEmptyLine(trimmed))
				}
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(retryDelay) * time.Second):
			}
		} else {
			return fmt.Errorf("SSH not available on %s after %d attempts: %s",
				ip, maxRetries, firstNonEmptyLine(strings.TrimSpace(string(output))))
		}
	}
	return nil
}

// firstNonEmptyLine returns the first non-empty line of s, trimmed.
// Helps keep the SSH-progress output tidy by collapsing OpenSSH's
// multiline warnings/errors to the most informative line.
func firstNonEmptyLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			return line
		}
	}
	return ""
}

// displaySuccess displays the success message
func (r *ModularRunner) displaySuccess(outputs *core.InfrastructureOutputs) {
	fmt.Println("\n" + strings.Repeat("=", 70))
	fmt.Println("🎉 Deployment Complete!")
	fmt.Println(strings.Repeat("=", 70))

	// Get primary DNS/IP for access
	primaryAccess := ""
	if len(outputs.InstanceDNSNames) > 0 {
		primaryAccess = outputs.InstanceDNSNames[0]
	} else if len(outputs.InstanceIPs) > 0 {
		primaryAccess = outputs.InstanceIPs[0]
	}

	// Check if Rancher is deployed
	deployRancher := false
	if v, ok := r.Config.OrchestratorConfig["deploy_rancher"].(bool); ok {
		deployRancher = v
	}

	if deployRancher && primaryAccess != "" {
		fmt.Printf("\n📍 Rancher Dashboard: https://%s/dashboard\n", primaryAccess)
		fmt.Printf("🔑 Username: admin\n")
		fmt.Printf("🔑 Password: admin\n")
	}

	fmt.Printf("\n📋 Cluster Details:\n")
	fmt.Printf("   - Provider: %s\n", r.Config.Provider)
	fmt.Printf("   - Orchestrator: %s\n", r.Config.Orchestrator)
	fmt.Printf("   - Nodes: %d\n", len(outputs.InstanceIPs))

	// Display orchestrator version if available
	if version, ok := r.Config.OrchestratorConfig["rke2_version"].(string); ok && version != "" {
		fmt.Printf("   - RKE2 Version: %s\n", version)
	}
	if version, ok := r.Config.OrchestratorConfig["k3s_version"].(string); ok && version != "" {
		fmt.Printf("   - K3s Version: %s\n", version)
	}
	if version, ok := r.Config.OrchestratorConfig["rancher_version"].(string); ok && version != "" {
		fmt.Printf("   - Rancher Version: %s\n", version)
	}

	fmt.Printf("\n📝 Full logs: logs/deployment.log\n")
	fmt.Println(strings.Repeat("=", 70) + "\n")
}
