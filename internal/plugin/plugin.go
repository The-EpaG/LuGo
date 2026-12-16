package plugin

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/The-EpaG/Lugo/internal/gitops"
	"github.com/The-EpaG/Lugo/internal/manifest"
	"github.com/The-EpaG/Lugo/internal/ui"
	"github.com/The-EpaG/Lugo/internal/version"
)

func GetPluginManifest(pluginName string) (*manifest.PluginManifest, error) {
	installedPlugins, err := ListPlugins()
	if err != nil {
		return nil, fmt.Errorf("could not check installed plugins: %w", err)
	}
	for _, p := range installedPlugins {
		if p.Name == pluginName {
			return &p, nil
		}
	}

	return nil, nil
}

// Install clones and installs a plugin repository at the given tag. The
// manifest version must match the tag version. onManifest, when not nil, is
// called after reading the manifest and before moving the plugin into place;
// returning an error aborts the installation.
func Install(repoURL, tag string, onManifest func(*manifest.PluginManifest) error) (*manifest.PluginManifest, error) {
	pluginDir, err := PluginDir()
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(pluginDir, 0755); err != nil {
		return nil, fmt.Errorf("could not create plugin directory %q: %w", pluginDir, err)
	}

	tempPluginPath, err := gitops.CloneTag(repoURL, tag, pluginDir)
	if err != nil {
		return nil, fmt.Errorf("could not clone repository: %w", err)
	}
	defer os.RemoveAll(tempPluginPath)

	pluginManifest, err := manifest.Read(tempPluginPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read plugin manifest: %w", err)
	}

	if !version.ManifestVersionMatches(tag, pluginManifest.Version) {
		return nil, fmt.Errorf("manifest version %q does not match tag %q", pluginManifest.Version, tag)
	}

	if existingPlugin, err := GetPluginManifest(pluginManifest.Name); err != nil {
		return nil, fmt.Errorf("could not check installed plugins: %w", err)
	} else if existingPlugin != nil {
		return nil, fmt.Errorf("plugin %q is already installed", existingPlugin.Name)
	}

	if onManifest != nil {
		if err := onManifest(pluginManifest); err != nil {
			return nil, err
		}
	}

	pluginPath := filepath.Join(pluginDir, pluginManifest.Name)
	if err := os.Rename(tempPluginPath, pluginPath); err != nil {
		return nil, fmt.Errorf("failed to move plugin to destination: %w", err)
	}

	ui.Infof("Plugin %q successfully installed in %s\n", pluginManifest.Name, pluginPath)
	return pluginManifest, nil
}

// InstallLocal creates a symlink in the plugin directory pointing to a local
// plugin directory, for development only.
func InstallLocal(pluginPath string, onManifest func(*manifest.PluginManifest) error) (*manifest.PluginManifest, error) {
	absPath, err := filepath.Abs(pluginPath)
	if err != nil {
		return nil, fmt.Errorf("could not resolve plugin path %q: %w", pluginPath, err)
	}

	realPath, err := filepath.EvalSymlinks(absPath)
	if err != nil {
		return nil, fmt.Errorf("could not resolve plugin path %q: %w", pluginPath, err)
	}

	pluginManifest, err := manifest.Read(realPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read plugin manifest: %w", err)
	}

	if existingPlugin, err := GetPluginManifest(pluginManifest.Name); err != nil {
		return nil, fmt.Errorf("could not check installed plugins: %w", err)
	} else if existingPlugin != nil {
		return nil, fmt.Errorf("plugin %q is already installed", existingPlugin.Name)
	}

	if onManifest != nil {
		if err := onManifest(pluginManifest); err != nil {
			return nil, err
		}
	}

	pluginDir, err := PluginDir()
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(pluginDir, 0755); err != nil {
		return nil, fmt.Errorf("could not create plugin directory %q: %w", pluginDir, err)
	}

	linkPath := filepath.Join(pluginDir, pluginManifest.Name)
	if err := os.Symlink(realPath, linkPath); err != nil {
		return nil, fmt.Errorf("failed to create symlink %q: %w", linkPath, err)
	}

	ui.Warnf("Plugin %q installed in local development mode from %s: for development only, not recommended for normal use.", pluginManifest.Name, realPath)
	return pluginManifest, nil
}

// Remove uninstalls a plugin. Local plugins only lose their symlink, never the
// source directory. The plugin data directory is removed unless keepData is true.
func Remove(pluginName string, keepData bool) error {
	pluginManifest, err := GetPluginManifest(pluginName)
	if err != nil {
		return fmt.Errorf("could not check installed plugins: %w", err)
	}
	if pluginManifest == nil {
		return fmt.Errorf("plugin %q is not installed", pluginName)
	}

	if pluginManifest.Local {
		if err := os.Remove(*pluginManifest.Path); err != nil {
			return fmt.Errorf("failed to remove plugin link %q: %w", *pluginManifest.Path, err)
		}
	} else {
		if err := os.RemoveAll(*pluginManifest.Path); err != nil {
			return fmt.Errorf("failed to remove plugin directory %q: %w", *pluginManifest.Path, err)
		}
	}

	if !keepData {
		dataDir, err := DataDir(pluginManifest.Name)
		if err != nil {
			return err
		}
		if err := os.RemoveAll(dataDir); err != nil {
			return fmt.Errorf("failed to remove plugin data directory %q: %w", dataDir, err)
		}
	}

	return nil
}

func ListPlugins() ([]manifest.PluginManifest, error) {
	pluginDir, err := PluginDir()
	if err != nil {
		return nil, err
	}

	if _, err := os.Stat(pluginDir); os.IsNotExist(err) {
		return nil, nil
	}

	entries, err := os.ReadDir(pluginDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read plugin directory %q: %w", pluginDir, err)
	}

	var plugins []manifest.PluginManifest
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}

		pluginPath := filepath.Join(pluginDir, entry.Name())
		isLink := entry.Type()&os.ModeSymlink != 0

		if isLink {
			info, err := os.Stat(pluginPath)
			if err != nil {
				return nil, fmt.Errorf("failed to follow plugin symlink %q: %w", pluginPath, err)
			}
			if !info.IsDir() {
				continue
			}
		} else if !entry.IsDir() {
			continue
		}

		pluginManifest, err := manifest.Read(pluginPath)
		if err != nil {
			return nil, fmt.Errorf("failed to read manifest for plugin in %q: %w", pluginPath, err)
		}

		pluginManifest.Path = &pluginPath
		if isLink {
			pluginManifest.Local = true
			if target, err := os.Readlink(pluginPath); err == nil {
				pluginManifest.LinkTarget = target
			}
		}
		plugins = append(plugins, *pluginManifest)
	}

	return plugins, nil
}
