package cmd

import (
	"os"
	"oumi/cmd/explain"
	"oumi/cmd/replicate"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "oumi",
	Short: "A simple replication engine for yashiro-miko",
	Long:  "A replication engine that replicate how yashiro-miko behaves under multiple probable-fraud scenarios",
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.AddCommand(explain.NewExplainCmd())
	rootCmd.AddCommand(replicate.NewReplicateCmd())
}
