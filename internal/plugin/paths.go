package plugin

import (
	"fmt"
	"os"
	"path/filepath"
)

const PluginDirEnv = "LUGO_PLUGIN_DIR"

// PluginDir returns the directory where plugins are installed.
// LUGO_PLUGIN_DIR overrides the default XDG location.
func PluginDir() (string, error) {
	if dir := os.Getenv(PluginDirEnv); dir != "" {
		return dir, nil
	}

	if dataHome := os.Getenv("XDG_DATA_HOME"); dataHome != "" {
		return filepath.Join(dataHome, "lugo", "plugins"), nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("could not determine user home directory: %w", err)
	}

	return filepath.Join(home, ".local", "share", "lugo", "plugins"), nil
}
