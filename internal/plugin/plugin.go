package plugin

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/The-EpaG/Lugo/internal/gitops"
	"github.com/The-EpaG/Lugo/internal/manifest"
	"github.com/The-EpaG/Lugo/internal/ui"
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

func Install(repoURL, ref string) error {
	pluginDir, err := PluginDir()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(pluginDir, 0755); err != nil {
		return fmt.Errorf("could not create plugin directory %q: %w", pluginDir, err)
	}

	tempPluginPath, err := gitops.Clone(repoURL, ref, pluginDir)
	if err != nil {
		return fmt.Errorf("could not clone repository: %w", err)
	}
	defer os.RemoveAll(tempPluginPath)

	pluginManifest, err := manifest.Read(tempPluginPath)
	if err != nil {
		return fmt.Errorf("failed to read plugin manifest: %w", err)
	}

	if existingPlugin, err := GetPluginManifest(pluginManifest.Name); err != nil {
		return fmt.Errorf("could not check installed plugins: %w", err)
	} else if existingPlugin != nil {
		return fmt.Errorf("plugin %q is already installed", existingPlugin.Name)
	}

	pluginPath := filepath.Join(pluginDir, pluginManifest.Name)
	if err := os.Rename(tempPluginPath, pluginPath); err != nil {
		return fmt.Errorf("failed to move plugin to destination: %w", err)
	}

	ui.Infof("Plugin %q successfully installed in %s\n", pluginManifest.Name, pluginPath)
	return nil
}

func Remove(pluginName string) error {
	pluginManifest, err := GetPluginManifest(pluginName)
	if err != nil {
		return fmt.Errorf("could not check installed plugins: %w", err)
	}
	if pluginManifest == nil {
		return fmt.Errorf("plugin %q is not installed", pluginName)
	}
	if err := os.RemoveAll(*pluginManifest.Path); err != nil {
		return fmt.Errorf("failed to remove plugin directory %q: %w", *pluginManifest.Path, err)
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
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}

		pluginPath := filepath.Join(pluginDir, entry.Name())
		pluginManifest, err := manifest.Read(pluginPath)
		if err != nil {
			return nil, fmt.Errorf("failed to read manifest for plugin in %q: %w", pluginPath, err)
		}

		pluginManifest.Path = &pluginPath
		plugins = append(plugins, *pluginManifest)
	}

	return plugins, nil
}
