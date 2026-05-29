package main

import (
	"fmt"
	"os"

	"github.com/combproject/comb/pkg/version"
	"github.com/spf13/cobra"
)

func main() {
	if err := rootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func rootCmd() *cobra.Command {
	var host string

	root := &cobra.Command{
		Use:   "comb",
		Short: "Comb CLI — cluster and container management",
	}
	root.PersistentFlags().StringVarP(&host, "host", "H", "unix:///run/comb/combd.sock", "daemon socket to connect to")

	// version
	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("comb version %s (API %s)\n", version.Version, version.APIVersion)
		},
	})

	// cluster subcommands
	clusterCmd := &cobra.Command{
		Use:   "cluster",
		Short: "Manage the Comb cluster",
	}
	clusterCmd.AddCommand(
		&cobra.Command{
			Use:   "init",
			Short: "Initialize a new cluster on this node",
			RunE: func(cmd *cobra.Command, args []string) error {
				fmt.Println("Cluster init not yet implemented (Phase 3)")
				return nil
			},
		},
		&cobra.Command{
			Use:   "join [seed-address]",
			Short: "Join an existing cluster",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				fmt.Printf("Joining cluster via %s (Phase 3)\n", args[0])
				return nil
			},
		},
		&cobra.Command{
			Use:   "status",
			Short: "Show cluster status",
			RunE: func(cmd *cobra.Command, args []string) error {
				fmt.Println("Cluster status (Phase 3)")
				return nil
			},
		},
	)
	root.AddCommand(clusterCmd)

	// node subcommands
	nodeCmd := &cobra.Command{
		Use:   "node",
		Short: "Manage cluster nodes",
	}
	nodeCmd.AddCommand(
		&cobra.Command{
			Use:   "ls",
			Short: "List nodes in the cluster",
			RunE: func(cmd *cobra.Command, args []string) error {
				fmt.Println("Node list (Phase 3)")
				return nil
			},
		},
	)
	root.AddCommand(nodeCmd)

	// service subcommands
	serviceCmd := &cobra.Command{
		Use:   "service",
		Short: "Manage cluster services",
	}
	serviceCmd.AddCommand(
		&cobra.Command{
			Use:   "ls",
			Short: "List services",
			RunE: func(cmd *cobra.Command, args []string) error {
				fmt.Println("Service list (Phase 3)")
				return nil
			},
		},
	)
	root.AddCommand(serviceCmd)

	return root
}
