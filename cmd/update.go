package cmd

import (
	"fmt"

	"github.com/The-EpaG/LuGo/internal/gitops"
	"github.com/The-EpaG/LuGo/internal/manifest"
	"github.com/The-EpaG/LuGo/internal/plugin"
	"github.com/The-EpaG/LuGo/internal/ui"
	"github.com/spf13/cobra"
)

var updatePre bool

var updateCmd = &cobra.Command{
	Use:   "update [plugins...]",
	Short: "Check for updates for installed plugins",
	Long:  `Check for updates for installed plugins by comparing installed versions with the latest remote semver tags.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		var installedPlugins []manifest.PluginManifest
		if len(args) > 0 {
			for _, pluginName := range args {
				pluginManifest, err := plugin.GetPluginManifest(pluginName)
				if err != nil {
					return err
				}
				if pluginManifest == nil {
					return fmt.Errorf("plugin %q is not installed", pluginName)
				}
				if pluginManifest.Local {
					return fmt.Errorf("plugin %q is a local development install and cannot be updated", pluginName)
				}
				installedPlugins = append(installedPlugins, *pluginManifest)
			}
		} else {
			allPlugins, err := plugin.ListPlugins()
			if err != nil {
				return fmt.Errorf("error retrieving the list of installed plugins: %w", err)
			}
			for _, p := range allPlugins {
				if p.Local {
					ui.Warnf("Skipping local development plugin %q", p.Name)
					continue
				}
				installedPlugins = append(installedPlugins, p)
			}
			if len(installedPlugins) == 0 {
				ui.Info("No installed plugins to check for updates.")
				return nil
			}
		}

		ui.Info("Checking for updates...")
		upgradablePlugins, checkErrors := gitops.CheckForUpdates(installedPlugins, updatePre)

		if len(checkErrors) > 0 {
			for _, err := range checkErrors {
				ui.Error(err)
			}
			return fmt.Errorf("%d errors occurred", len(checkErrors))
		}

		if len(upgradablePlugins) == 0 {
			ui.Info("All plugins are up to date.")
		} else {
			ui.Infof("%d plugins can be upgraded.\n", len(upgradablePlugins))
			for _, p := range upgradablePlugins {
				ui.Infof("  - %s %s -> %s (%s)\n", p.Name, p.Version, p.NewVersion, p.NewTag)
			}
			ui.Info("Run 'lugo upgrade' to update all installed plugins.")
		}

		return nil
	},
}

func init() {
	updateCmd.Flags().BoolVar(&updatePre, "pre", false, "Consider prerelease tags")
	rootCmd.AddCommand(updateCmd)
}
