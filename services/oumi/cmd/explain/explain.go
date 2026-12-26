package explain

import (
	"errors"
	"fmt"
	"os"
	"oumi/internal/domain"
	"oumi/internal/tui"

	"github.com/spf13/cobra"
)

var short bool
var long bool

func NewExplainCmd() *cobra.Command {
	explainCmd := &cobra.Command{
		Use:          "explain",
		Short:        "Simply explain how the pointed services work",
		Long:         "An explanation of how the given services (yaotose/miko/tsubaki/azami) work",
		ValidArgs:    []cobra.Completion{"yaotose", "miko", "tsubaki", "azami", "oumi"},
		Args:         cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !short && !long {
				return errors.New("failed to explain: no flag provided\nUsage:\n    oumi explain <service> --<short/long>")
			}

			topic := args[0]
			render := tui.NewColor(args[0])

			if short {
				_, _ = fmt.Fprintln(os.Stdout, render.Render(domain.ExplainShort[topic]))
				return nil
			}

			_, _ = fmt.Fprintln(os.Stdout, render.Render(domain.ExplainLong[topic]))
			return nil
		},
	}

	explainCmd.Flags().BoolVarP(&short, "short", "s", false, "show the short explanation")
	explainCmd.Flags().BoolVarP(&long, "long", "l", false, "show the long explanation")

	return explainCmd
}
