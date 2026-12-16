package cmd

import (
	"github.com/The-EpaG/Lugo/internal/plugin"
	"github.com/The-EpaG/Lugo/internal/ui"
	"github.com/spf13/cobra"
)

var installCmd = &cobra.Command{
	Use:   "install <url> [ref]",
	Short: "Install a plugin from a git repository",
	Long:  `Install a plugin from a git repository.`,
	Args:  cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		repoURL := args[0]
		ref := ""
		if len(args) == 2 {
			ref = args[1]
		}

		ui.Infof("Installing plugin from %s...\n", repoURL)
		return plugin.Install(repoURL, ref)
	},
}

func init() {
	rootCmd.AddCommand(installCmd)
}
