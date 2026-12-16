package cmd

import (
	"fmt"

	"github.com/The-EpaG/Lugo/internal/plugin"
	"github.com/The-EpaG/Lugo/internal/ui"
	"github.com/spf13/cobra"
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List all installed plugins",
	Long:  `List all installed plugins.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		plugins, err := plugin.ListPlugins()
		if err != nil {
			return fmt.Errorf("error listing plugins: %w", err)
		}
		if len(plugins) == 0 {
			ui.Info("No plugins installed.")
			return nil
		}
		ui.Info("Installed plugins:")
		for _, p := range plugins {
			ui.Infof("  - %s (v%s)\n", p.Name, p.Version)
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(listCmd)
}
