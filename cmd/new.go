package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/The-EpaG/LuGo/internal/gitops"
	"github.com/The-EpaG/LuGo/internal/manifest"
	"github.com/The-EpaG/LuGo/internal/ui"
	"github.com/spf13/cobra"
)

const defaultTemplateURL = "https://github.com/The-EpaG/LuGo-BasePlugin.git"

var newTemplateURL string

var newCmd = &cobra.Command{
	Use:   "new <name> [dir]",
	Short: "Create a new plugin from the LuGo-BasePlugin template",
	Long:  `Create a new plugin directory from the LuGo-BasePlugin template and initialize a Git repository.`,
	Args:  cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]
		dir := "."
		if len(args) == 2 {
			dir = args[1]
		}

		target, err := createPlugin(name, dir, newTemplateURL)
		if err != nil {
			return err
		}

		ui.Infof("Plugin %q created in %s\n", name, target)
		return nil
	},
}

func init() {
	newCmd.Flags().StringVar(&newTemplateURL, "template", defaultTemplateURL, "Git URL of the template plugin repository")
	rootCmd.AddCommand(newCmd)
}

func createPlugin(name, dir, templateURL string) (string, error) {
	if err := manifest.ValidateName(name); err != nil {
		return "", err
	}

	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("could not resolve directory %q: %w", dir, err)
	}

	target := filepath.Join(absDir, name)
	emptyTargetExists := false
	if info, err := os.Stat(target); err == nil {
		if !info.IsDir() {
			return "", fmt.Errorf("destination %q already exists and is not a directory", target)
		}
		entries, err := os.ReadDir(target)
		if err != nil {
			return "", fmt.Errorf("could not read destination %q: %w", target, err)
		}
		if len(entries) > 0 {
			return "", fmt.Errorf("destination %q already exists and is not empty", target)
		}
		emptyTargetExists = true
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("could not check destination %q: %w", target, err)
	}

	if err := os.MkdirAll(absDir, 0755); err != nil {
		return "", fmt.Errorf("could not create parent directory %q: %w", absDir, err)
	}

	cloneParent, err := os.MkdirTemp(absDir, ".lugo-new-*")
	if err != nil {
		return "", fmt.Errorf("could not create temporary directory: %w", err)
	}
	defer os.RemoveAll(cloneParent)

	clonedPath, err := gitops.Clone(templateURL, "", cloneParent)
	if err != nil {
		return "", fmt.Errorf("could not clone template repository: %w", err)
	}

	if err := os.RemoveAll(filepath.Join(clonedPath, ".git")); err != nil {
		return "", fmt.Errorf("could not remove template git directory: %w", err)
	}

	pluginManifest, err := manifest.Read(clonedPath)
	if err != nil {
		return "", fmt.Errorf("failed to read template manifest: %w", err)
	}

	commandName := name
	pluginManifest.Name = name
	pluginManifest.CommandName = &commandName
	pluginManifest.Description = "A LuGo plugin"
	pluginManifest.Author = gitConfigUserName()
	pluginManifest.Permissions = nil
	if err := manifest.Write(clonedPath, pluginManifest); err != nil {
		return "", fmt.Errorf("failed to write plugin manifest: %w", err)
	}

	if err := initGitRepo(clonedPath); err != nil {
		return "", err
	}

	if emptyTargetExists {
		if err := os.Remove(target); err != nil {
			return "", fmt.Errorf("could not replace empty destination %q: %w", target, err)
		}
	}

	if err := os.Rename(clonedPath, target); err != nil {
		return "", fmt.Errorf("failed to move plugin to %q: %w", target, err)
	}

	return target, nil
}

func gitConfigUserName() string {
	out, err := exec.Command("git", "config", "user.name").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func initGitRepo(dir string) error {
	commands := [][]string{
		{"init", "-b", "main"},
		{"add", "-A"},
		{"commit", "-m", "Initial commit"},
	}

	for _, args := range commands {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("git %s failed: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
		}
	}

	return nil
}
