package main

import (
	"fmt"
	"os"

	"github.com/Felipalds/rancher-tui/cmd"
	"github.com/Felipalds/rancher-tui/internal/cluster"
	"github.com/Felipalds/rancher-tui/internal/core"
	dockerorch "github.com/Felipalds/rancher-tui/internal/orchestrators/docker"
	"github.com/Felipalds/rancher-tui/internal/orchestrators/k3s"
	"github.com/Felipalds/rancher-tui/internal/orchestrators/rke2"
	"github.com/Felipalds/rancher-tui/internal/providers/aws"
	"github.com/spf13/cobra"
)

func init() {
	// Register providers
	core.GlobalRegistry.RegisterProvider(aws.NewProvider())

	// Register orchestrators
	core.GlobalRegistry.RegisterOrchestrator(rke2.NewOrchestrator())
	core.GlobalRegistry.RegisterOrchestrator(k3s.NewOrchestrator())
	core.GlobalRegistry.RegisterOrchestrator(dockerorch.NewOrchestrator())
}

func main() {
	var force bool

	var rootCmd = &cobra.Command{
		Use:   "rancher-tui",
		Short: "A TUI for creating and managing the Rancher product family",
		Long:  "rancher-tui is a terminal UI for creating and managing Rancher, Longhorn, RKE2, K3s and related products across cloud environments",
		Run: func(c *cobra.Command, args []string) {
			// Launch the fullscreen TUI application
			cmd.LaunchTUI()
		},
	}

	// LIST command
	var listCmd = &cobra.Command{
		Use:   "list",
		Short: "List all clusters",
		Run: func(c *cobra.Command, args []string) {
			if err := cluster.ListClusters(); err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				os.Exit(1)
			}
		},
	}

	// CREATE command — opens the modern TUI on the cluster-creation form, or
	// creates a cluster non-interactively from a YAML spec when given -f.
	var createFile string
	var createCmd = &cobra.Command{
		Use:   "create",
		Short: "Create a new cluster (interactive TUI, or from a YAML spec with -f)",
		RunE: func(c *cobra.Command, args []string) error {
			if createFile != "" {
				return cluster.CreateClusterFromFile(createFile)
			}
			cmd.LaunchCreateTUI()
			return nil
		},
	}
	createCmd.Flags().StringVarP(&createFile, "file", "f", "", "Create a cluster from a YAML spec instead of the TUI")

	// DELETE command
	var deleteCmd = &cobra.Command{
		Use:   "delete <cluster-name>",
		Short: "Delete a cluster",
		Args:  cobra.ExactArgs(1),
		Run: func(c *cobra.Command, args []string) {
			name := args[0]
			if err := cluster.DeleteCluster(name, force); err != nil {
				fmt.Fprintf(os.Stderr, "Error: %v\n", err)
				os.Exit(1)
			}
		},
	}

	deleteCmd.Flags().BoolVarP(&force, "force", "f", false, "Skip confirmation prompt")

	// LIST-PROVIDERS command
	var listProvidersCmd = &cobra.Command{
		Use:   "list-providers",
		Short: "List all registered cloud providers",
		Run: func(c *cobra.Command, args []string) {
			providers := core.GlobalRegistry.ListProviders()
			fmt.Println("Registered Providers:")
			for _, p := range providers {
				fmt.Printf("  - %s\n", p)
			}
		},
	}

	// LIST-ORCHESTRATORS command
	var listOrchestratorsCmd = &cobra.Command{
		Use:   "list-orchestrators",
		Short: "List all registered Kubernetes orchestrators",
		Run: func(c *cobra.Command, args []string) {
			orchestrators := core.GlobalRegistry.ListOrchestrators()
			fmt.Println("Registered Orchestrators:")
			for _, o := range orchestrators {
				fmt.Printf("  - %s\n", o)
			}
		},
	}

	// Add commands to root
	rootCmd.AddCommand(listCmd)
	rootCmd.AddCommand(createCmd)
	rootCmd.AddCommand(deleteCmd)
	rootCmd.AddCommand(listProvidersCmd)
	rootCmd.AddCommand(listOrchestratorsCmd)

	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
