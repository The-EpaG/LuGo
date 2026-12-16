package cmd

import (
	"fmt"
	"strings"

	"github.com/The-EpaG/Lugo/internal/gitops"
	"github.com/The-EpaG/Lugo/internal/manifest"
	"github.com/The-EpaG/Lugo/internal/plugin"
	"github.com/The-EpaG/Lugo/internal/ui"
	"github.com/The-EpaG/Lugo/internal/version"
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
By default the latest stable tag is installed; use --version <tag> to pick a
specific version or --pre to include prerelease tags.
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

		var tag string
		if installVersion != "" {
			found, ok := version.ResolveTag(tags, installVersion)
			if !ok {
				return fmt.Errorf("tag %q not found in repository (available tags: %s)", installVersion, strings.Join(tags, ", "))
			}
			tag = found
		} else {
			latest, ok := version.LatestTag(tags, installPre)
			if !ok {
				if !installPre {
					return fmt.Errorf("no stable tag found in repository (use --pre to include prereleases or --version <tag>)")
				}
				return fmt.Errorf("no valid semver tags found in repository")
			}
			tag = latest
		}

		ui.Infof("Using tag %s\n", tag)
		_, err = plugin.Install(repoURL, tag, onManifest)
		return err
	},
}

func init() {
	installCmd.Flags().BoolVar(&installLocal, "local", false, "Install a local plugin directory for development (creates a symlink)")
	installCmd.Flags().BoolVar(&installYes, "yes", false, "Approve requested permissions without asking")
	installCmd.Flags().StringVar(&installVersion, "version", "", "Install a specific tag/version (e.g. 1.2.3 or v1.2.3)")
	installCmd.Flags().BoolVar(&installPre, "pre", false, "Include prerelease tags when choosing the latest version")
	rootCmd.AddCommand(installCmd)
}
