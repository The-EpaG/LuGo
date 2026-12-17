package cmd

import (
	"fmt"
	"strings"

	"github.com/The-EpaG/LuGo/internal/plugin"
	"github.com/The-EpaG/LuGo/internal/ui"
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
			line := fmt.Sprintf("  - %s (v%s)", p.Name, p.Version)
			if p.Description != "" {
				line += " - " + p.Description
			}
			if p.Local {
				line += fmt.Sprintf(" [local: %s]", p.LinkTarget)
			}
			ui.Info(strings.TrimRight(line, " "))
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(listCmd)
}
