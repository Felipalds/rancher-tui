package cluster

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Felipalds/rancher-tui/internal/config"
)

const defaultConfigPath = "config.yaml"

// ANSI color codes for status indicators
const (
	colorReset  = "\033[0m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorRed    = "\033[31m"
	colorCyan   = "\033[36m"
	colorGray   = "\033[90m"
)

// getStatusDisplay returns a color-coded status indicator
func getStatusDisplay(status string) string {
	switch status {
	case "running":
		return colorGreen + "● running" + colorReset
	case "pending":
		return colorYellow + "⚠ pending" + colorReset
	case "failed":
		return colorRed + "✗ failed" + colorReset
	case "creating":
		return colorCyan + "⟳ creating" + colorReset
	case "deleting":
		return colorGray + "◐ deleting" + colorReset
	default:
		return colorGray + "○ " + status + colorReset
	}
}

// ListClusters displays all clusters in a table format
func ListClusters() error {
	cfg, err := config.LoadClustersConfig(defaultConfigPath)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	if len(cfg.Clusters) == 0 {
		fmt.Println("No clusters found.")
		fmt.Println("\nUse 'rancher-tui create' to create a new cluster.")
		return nil
	}

	// Create table writer
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "NAME\tSTATUS\tNODES\tREGION\tCREATED\tRANCHER URL")
	fmt.Fprintln(w, strings.Repeat("-", 80))

	for name, cluster := range cfg.Clusters {
		age := formatAge(cluster.CreatedAt)
		nodeCount := cluster.Cluster.InstanceCount

		// Get region from provider config
		region := "-"
		if r, ok := cluster.Provider.Config["region"].(string); ok {
			region = r
		}

		rancherURL := cluster.RancherURL
		if rancherURL == "" {
			rancherURL = "-"
		}

		status := cluster.Status
		if status == "" {
			status = "unknown"
		}

		fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\t%s\n",
			name,
			getStatusDisplay(status),
			nodeCount,
			region,
			age,
			rancherURL,
		)
	}

	w.Flush()
	return nil
}

// DeleteCluster deletes a cluster and its resources
func DeleteCluster(name string, force bool) error {
	// Load clusters config
	cfg, err := config.LoadClustersConfig(defaultConfigPath)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}

	// Check if cluster exists
	cluster, exists := cfg.GetCluster(name)
	if !exists {
		return fmt.Errorf("cluster '%s' not found", name)
	}

	// Confirm deletion
	if !force {
		fmt.Printf("Are you sure you want to delete cluster '%s'? (yes/no): ", name)
		var response string
		fmt.Scanln(&response)
		if response != "yes" {
			fmt.Println("Deletion cancelled.")
			return nil
		}
	}

	fmt.Printf("Deleting cluster '%s'...\n", name)

	// Update status to deleting
	cluster.Status = "deleting"
	_ = config.Mutate(defaultConfigPath, func(cfg *config.ClustersConfig) {
		cfg.AddCluster(name, cluster)
	})

	// Destroy infrastructure
	buildDir := cluster.BuildDir
	if buildDir == "" {
		buildDir = filepath.Join("clusters", name)
	}

	if _, err := os.Stat(buildDir); !os.IsNotExist(err) {
		fmt.Println("Destroying infrastructure...")
		cmd := exec.Command("tofu", "destroy", "-auto-approve")
		cmd.Dir = buildDir
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr

		if err := cmd.Run(); err != nil {
			fmt.Printf("Warning: failed to destroy infrastructure: %v\n", err)
			fmt.Println("You may need to manually clean up AWS resources.")
		}

		// Remove build directory
		fmt.Println("Removing build directory...")
		if err := os.RemoveAll(buildDir); err != nil {
			fmt.Printf("Warning: failed to remove build directory: %v\n", err)
		}
	}

	// Remove from config
	if err := config.Mutate(defaultConfigPath, func(cfg *config.ClustersConfig) {
		cfg.DeleteCluster(name)
	}); err != nil {
		return fmt.Errorf("failed to save config: %w", err)
	}

	fmt.Printf("✓ Cluster '%s' deleted successfully!\n", name)
	return nil
}

// formatAge converts a time to a human-readable age string
func formatAge(t time.Time) string {
	if t.IsZero() {
		return "-"
	}

	duration := time.Since(t)
	hours := int(duration.Hours())

	if hours < 1 {
		minutes := int(duration.Minutes())
		return fmt.Sprintf("%dm", minutes)
	} else if hours < 24 {
		return fmt.Sprintf("%dh", hours)
	} else {
		days := hours / 24
		return fmt.Sprintf("%dd", days)
	}
}
