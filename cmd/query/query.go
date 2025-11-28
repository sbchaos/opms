package query

import (
	"github.com/spf13/cobra"

	"github.com/sbchaos/opms/lib/config"
)

func NewQueryCommand(cfg *config.Config) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "query",
		Short:   "Commands for managing queries",
		Example: "opms query [sub-command]",
	}

	cmd.AddCommand(
		NewTestParserCommand(cfg),
		//NewTransformCommand(cfg),
		//NewMergeCommand(cfg),
	)
	return cmd
}
