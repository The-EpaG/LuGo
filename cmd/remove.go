package cmd

import (
	"fmt"

	"github.com/The-EpaG/Lugo/internal/plugin"
	"github.com/The-EpaG/Lugo/internal/ui"
	"github.com/spf13/cobra"
)

var removeCmd = &cobra.Command{
	Use:   "remove <name>",
	Short: "Remove an installed plugin",
	Long:  `Remove an installed plugin.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		pluginName := args[0]

		ui.Infof("Removing plugin %q...\n", pluginName)
		if err := plugin.Remove(pluginName); err != nil {
			return fmt.Errorf("failed to remove plugin: %w", err)
		}

		ui.Info("Plugin removed successfully.")
		return nil
	},
}

func init() {
	rootCmd.AddCommand(removeCmd)
}
