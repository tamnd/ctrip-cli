package cli

import (
	"github.com/spf13/cobra"
)

func (a *App) searchCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "search <query>",
		Short: "Search Ctrip hotels and destinations",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			n := a.effectiveLimit(15)
			a.progressf("searching for %q...", args[0])
			results, err := a.client.Search(cmd.Context(), args[0])
			if err != nil {
				return codeError(exitError, err)
			}
			if len(results) > n {
				results = results[:n]
			}
			return a.renderOrEmpty(results, len(results))
		},
	}
}
