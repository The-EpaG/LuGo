package cmd

import (
	"fmt"

	"github.com/The-EpaG/Lugo/internal/plugin"
	"github.com/The-EpaG/Lugo/internal/ui"
	"github.com/spf13/cobra"
)

var installLocal bool

var installCmd = &cobra.Command{
	Use:   "install <url>",
	Short: "Install a plugin from a git repository or a local directory",
	Long: `Install a plugin from a git repository.
With --local, install a local plugin directory for development by creating a symlink in the plugin directory.`,
	Args: cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if installLocal {
			if len(args) != 1 {
				return fmt.Errorf("install --local expects exactly one argument: <path>")
			}
			ui.Infof("Installing local plugin from %s...\n", args[0])
			return plugin.InstallLocal(args[0])
		}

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
	installCmd.Flags().BoolVar(&installLocal, "local", false, "Install a local plugin directory for development (creates a symlink)")
	rootCmd.AddCommand(installCmd)
}
