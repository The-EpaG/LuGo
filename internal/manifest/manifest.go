package manifest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type PluginManifest struct {
	Name        string  `json:"name"`
	Version     string  `json:"version"`
	CommandName *string `json:"command"`
	Path        *string
	NewVersion  string
}

const MANIFEST_FILE_NAME = "manifest.json"

func Read(pluginPath string) (*PluginManifest, error) {
	manifestPath := filepath.Join(pluginPath, MANIFEST_FILE_NAME)
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, err
	}

	m, err := Parse(data)
	if err != nil {
		return nil, err
	}

	if err := m.Validate(); err != nil {
		return nil, err
	}

	return m, nil
}

func Parse(data []byte) (*PluginManifest, error) {
	var m PluginManifest
	err := json.Unmarshal(data, &m)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (m *PluginManifest) Validate() error {
	name := strings.TrimSpace(m.Name)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("invalid plugin name %q", m.Name)
	}

	if strings.TrimSpace(m.Version) == "" {
		return fmt.Errorf("plugin %q has an empty version", m.Name)
	}

	if m.CommandName != nil {
		command := strings.TrimSpace(*m.CommandName)
		if command == "" || strings.ContainsAny(command, " \t\r\n") {
			return fmt.Errorf("plugin %q has an invalid command %q", m.Name, *m.CommandName)
		}
	}

	return nil
}

func (m *PluginManifest) Command() string {
	if m.CommandName == nil || strings.TrimSpace(*m.CommandName) == "" {
		return m.Name
	}
	return *m.CommandName
}

func (m *PluginManifest) IsUpgradable() bool {
	return m.Version != m.NewVersion
}
