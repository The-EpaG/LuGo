package cmd

import (
	"fmt"

	"github.com/The-EpaG/Lugo/internal/gitops"
	"github.com/The-EpaG/Lugo/internal/manifest"
	"github.com/The-EpaG/Lugo/internal/plugin"
	"github.com/The-EpaG/Lugo/internal/ui"
	"github.com/spf13/cobra"
)

var (
	upgradeYes bool
	upgradePre bool
)

var upgradeCmd = &cobra.Command{
	Use:   "upgrade [plugins...]",
	Short: "Upgrade installed plugins",
	Long:  `Upgrade installed plugins to the latest remote semver tag.`,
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
					return fmt.Errorf("plugin %q is a local development install and cannot be upgraded", pluginName)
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
				ui.Info("No installed plugins to upgrade.")
				return nil
			}
		}

		ui.Info("Checking for updates...")
		upgradablePlugins, checkErrors := gitops.CheckForUpdates(installedPlugins, upgradePre)
		if len(checkErrors) > 0 {
			for _, err := range checkErrors {
				ui.Error(err)
			}
			return fmt.Errorf("%d errors occurred", len(checkErrors))
		}
		if len(upgradablePlugins) == 0 {
			ui.Info("All plugins are up to date.")
			return nil
		}

		a := newAsker()
		for i := range upgradablePlugins {
			p := &upgradablePlugins[i]
			if p.RemoteManifest == nil {
				continue
			}
			if err := confirmUpgradePermissions(a, upgradeYes, p, p.RemoteManifest); err != nil {
				return err
			}
		}

		ui.Info("Upgrading plugins...")
		upgradedPlugins, upgradeErrors := gitops.UpgradePlugins(upgradablePlugins)
		if len(upgradeErrors) > 0 {
			for _, err := range upgradeErrors {
				ui.Error(err)
			}
			return fmt.Errorf("%d errors occurred", len(upgradeErrors))
		}

		for i := range upgradedPlugins {
			if err := saveApprovalAfterUpgrade(&upgradedPlugins[i]); err != nil {
				return fmt.Errorf("could not save approvals after upgrade: %w", err)
			}
		}

		if len(upgradedPlugins) > 0 {
			ui.Info("Upgrade complete.")
			for _, p := range upgradedPlugins {
				ui.Infof("  - %s %s\n", p.Name, p.Version)
			}
		}

		return nil
	},
}

func init() {
	upgradeCmd.Flags().BoolVar(&upgradeYes, "yes", false, "Approve changed permissions without asking")
	upgradeCmd.Flags().BoolVar(&upgradePre, "pre", false, "Consider prerelease tags")
	rootCmd.AddCommand(upgradeCmd)
}
