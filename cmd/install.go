package cmd

import (
	"fmt"
	"strings"

	"github.com/The-EpaG/LuGo/internal/gitops"
	"github.com/The-EpaG/LuGo/internal/manifest"
	"github.com/The-EpaG/LuGo/internal/plugin"
	"github.com/The-EpaG/LuGo/internal/ui"
	"github.com/The-EpaG/LuGo/internal/version"
	"github.com/spf13/cobra"
)

var (
	installLocal   bool
	installYes     bool
	installVersion string
	installPre     bool
)

var installCmd = &cobra.Command{
	Use:   "install <url>",
	Short: "Install a plugin from a git repository or a local directory",
	Long: `Install a plugin from a git repository using a semver tag.
By default the moving "stable" tag is installed when present (falling back to
the latest stable semver tag); use --version <tag> to pick a specific version
or --pre to include prerelease tags.
The plugin's requested permissions are shown and must be approved before installation completes.
With --local, install a local plugin directory for development by creating a symlink in the plugin directory.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		a := newAsker()
		onManifest := func(m *manifest.PluginManifest) error {
			_, err := approvePluginPermissions(a, installYes, m)
			return err
		}

		if installLocal {
			ui.Infof("Installing local plugin from %s...\n", args[0])
			_, err := plugin.InstallLocal(args[0], onManifest)
			return err
		}

		repoURL := args[0]
		ui.Infof("Installing plugin from %s...\n", repoURL)

		tags, err := gitops.ListRemoteTags(repoURL)
		if err != nil {
			return fmt.Errorf("could not list repository tags: %w", err)
		}
		if len(tags) == 0 {
			return fmt.Errorf("repository %q has no tags", repoURL)
		}

		tag, err := selectInstallTag(tags, installVersion, installPre)
		if err != nil {
			return err
		}

		ui.Infof("Using tag %s\n", tag)
		_, err = plugin.Install(repoURL, tag, onManifest)
		return err
	},
}

func hasTag(tags []string, name string) bool {
	for _, tag := range tags {
		if tag == name {
			return true
		}
	}
	return false
}

func selectInstallTag(tags []string, requested string, includePrerelease bool) (string, error) {
	hasStableTag := hasTag(tags, "stable")

	if requested == "" {
		if !includePrerelease && hasStableTag {
			return "stable", nil
		}
		latest, ok := version.LatestTag(tags, includePrerelease)
		if !ok {
			if !includePrerelease {
				return "", fmt.Errorf("no stable tag found in repository (use --pre to include prereleases or --version <tag>)")
			}
			return "", fmt.Errorf("no valid semver tags found in repository")
		}
		return latest, nil
	}

	if requested == "stable" {
		if hasStableTag {
			return "stable", nil
		}
		latest, ok := version.LatestTag(tags, false)
		if !ok {
			return "", fmt.Errorf("no stable tag found in repository")
		}
		return latest, nil
	}

	found, ok := version.ResolveTag(tags, requested)
	if !ok {
		return "", fmt.Errorf("tag %q not found in repository (available tags: %s)", requested, strings.Join(tags, ", "))
	}
	return found, nil
}

func init() {
	installCmd.Flags().BoolVar(&installLocal, "local", false, "Install a local plugin directory for development (creates a symlink)")
	installCmd.Flags().BoolVar(&installYes, "yes", false, "Approve requested permissions without asking")
	installCmd.Flags().StringVar(&installVersion, "version", "", "Install a specific tag/version (e.g. 1.2.3, v1.2.3, or stable)")
	installCmd.Flags().BoolVar(&installPre, "pre", false, "Include prerelease tags when choosing the latest version")
	rootCmd.AddCommand(installCmd)
}
