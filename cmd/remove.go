package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/The-EpaG/LuGo/internal/approvals"
	"github.com/The-EpaG/LuGo/internal/plugin"
	"github.com/The-EpaG/LuGo/internal/ui"
	"github.com/spf13/cobra"
)

var (
	removeYes      bool
	removeKeepData bool
)

var removeCmd = &cobra.Command{
	Use:   "remove <name>",
	Short: "Remove an installed plugin",
	Long:  `Remove an installed plugin, its data directory and its permission approvals.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		pluginName := args[0]

		pluginManifest, err := plugin.GetPluginManifest(pluginName)
		if err != nil {
			return err
		}
		if pluginManifest == nil {
			return fmt.Errorf("plugin %q is not installed", pluginName)
		}

		dataDir, err := plugin.DataDir(pluginManifest.Name)
		if err != nil {
			return err
		}

		var summary []string
		if pluginManifest.Local {
			summary = append(summary, fmt.Sprintf("plugin link: %s -> %s (source files are kept)", *pluginManifest.Path, pluginManifest.LinkTarget))
		} else {
			summary = append(summary, fmt.Sprintf("plugin directory: %s", *pluginManifest.Path))
		}
		if removeKeepData {
			summary = append(summary, fmt.Sprintf("data directory: %s (kept)", dataDir))
		} else {
			summary = append(summary, fmt.Sprintf("data directory: %s", dataDir))
		}
		summary = append(summary, "permission approvals")

		fmt.Fprintf(os.Stdout, "The following will be removed:\n  - %s\n", strings.Join(summary, "\n  - "))

		if !removeYes {
			a := newAsker()
			ok, err := a.confirm(fmt.Sprintf("Remove plugin %q?", pluginManifest.Name))
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("removal of plugin %q aborted", pluginManifest.Name)
			}
		}

		ui.Infof("Removing plugin %q...\n", pluginName)
		if err := plugin.Remove(pluginName, removeKeepData); err != nil {
			return fmt.Errorf("failed to remove plugin: %w", err)
		}
		if err := approvals.RemovePlugin(pluginManifest.Name); err != nil {
			return fmt.Errorf("failed to remove plugin approvals: %w", err)
		}

		ui.Info("Plugin removed successfully.")
		return nil
	},
}

func init() {
	removeCmd.Flags().BoolVar(&removeYes, "yes", false, "Remove without asking for confirmation")
	removeCmd.Flags().BoolVar(&removeKeepData, "keep-data", false, "Keep the plugin data directory")
	rootCmd.AddCommand(removeCmd)
}
