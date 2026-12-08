package replicate

import "github.com/spf13/cobra"

func NewReplicateCmd() *cobra.Command {
	replicateCmd := &cobra.Command{
		Use:       "replicate",
		Short:     "Run yashiro-miko to replicate a fraud scenario",
		Long:      "Example of how yashiro-miko operates under various fraudlent scenarios",
		ValidArgs: []cobra.Completion{"blacklist", "deformed-data", "account-takeover", "persuasion-based", "mule", "direct-prompt-injection", "undirect-prompt-injection", "identity", "rapid-drainage", "suspicious-foreign-jurisdiction", "contradictory-data"},
		Args:      cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
	}
}
