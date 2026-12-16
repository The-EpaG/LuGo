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
	Description string  `json:"description,omitempty"`
	Path        *string `json:"-"`
	NewVersion  string  `json:"-"`
	Local       bool    `json:"-"`
	LinkTarget  string  `json:"-"`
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

func Write(pluginPath string, m *PluginManifest) error {
	data, err := json.MarshalIndent(m, "", "    ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	return os.WriteFile(filepath.Join(pluginPath, MANIFEST_FILE_NAME), data, 0644)
}

func Parse(data []byte) (*PluginManifest, error) {
	var m PluginManifest
	err := json.Unmarshal(data, &m)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func ValidateName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("invalid plugin name %q", name)
	}
	return nil
}

func (m *PluginManifest) Validate() error {
	if err := ValidateName(m.Name); err != nil {
		return err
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
