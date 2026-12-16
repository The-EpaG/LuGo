package cmd

import (
	"fmt"

	"github.com/The-EpaG/Lugo/internal/manifest"
	"github.com/The-EpaG/Lugo/internal/plugin"
	"github.com/The-EpaG/Lugo/internal/ui"
	"github.com/spf13/cobra"
)

var (
	installLocal bool
	installYes   bool
)

var installCmd = &cobra.Command{
	Use:   "install <url>",
	Short: "Install a plugin from a git repository or a local directory",
	Long: `Install a plugin from a git repository.
With --local, install a local plugin directory for development by creating a symlink in the plugin directory.
The plugin's requested permissions are shown and must be approved before installation completes.`,
	Args: cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		a := newAsker()
		onManifest := func(m *manifest.PluginManifest) error {
			_, err := approvePluginPermissions(a, installYes, m)
			return err
		}

		if installLocal {
			if len(args) != 1 {
				return fmt.Errorf("install --local expects exactly one argument: <path>")
			}
			ui.Infof("Installing local plugin from %s...\n", args[0])
			_, err := plugin.InstallLocal(args[0], onManifest)
			return err
		}

		repoURL := args[0]
		ref := ""
		if len(args) == 2 {
			ref = args[1]
		}

		ui.Infof("Installing plugin from %s...\n", repoURL)
		_, err := plugin.Install(repoURL, ref, onManifest)
		return err
	},
}

func init() {
	installCmd.Flags().BoolVar(&installLocal, "local", false, "Install a local plugin directory for development (creates a symlink)")
	installCmd.Flags().BoolVar(&installYes, "yes", false, "Approve requested permissions without asking")
	rootCmd.AddCommand(installCmd)
}
