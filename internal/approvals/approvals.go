package approvals

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/The-EpaG/Lugo/internal/manifest"
)

const approvalsFileName = "approvals.json"

type Record struct {
	Fingerprint    string                `json:"fingerprint"`
	Permissions    *manifest.Permissions `json:"permissions,omitempty"`
	AlwaysCommands []string              `json:"always_commands,omitempty"`
}

type Store struct {
	Plugins map[string]Record `json:"plugins"`
}

// Dir returns the Lugo config directory (~/.config/lugo or $XDG_CONFIG_HOME/lugo).
func Dir() (string, error) {
	if configHome := os.Getenv("XDG_CONFIG_HOME"); configHome != "" {
		return filepath.Join(configHome, "lugo"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("could not determine user home directory: %w", err)
	}
	return filepath.Join(home, ".config", "lugo"), nil
}

func FilePath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, approvalsFileName), nil
}

func Load() (*Store, error) {
	path, err := FilePath()
	if err != nil {
		return nil, err
	}

	store := &Store{Plugins: map[string]Record{}}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return store, nil
		}
		return nil, fmt.Errorf("could not read approvals file %q: %w", path, err)
	}

	if len(bytes.TrimSpace(data)) == 0 {
		return store, nil
	}

	if err := json.Unmarshal(data, store); err != nil {
		return nil, fmt.Errorf("could not parse approvals file %q: %w", path, err)
	}
	if store.Plugins == nil {
		store.Plugins = map[string]Record{}
	}

	return store, nil
}

func Save(store *Store) error {
	path, err := FilePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("could not create config directory: %w", err)
	}

	data, err := json.MarshalIndent(store, "", "    ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0600); err != nil {
		return fmt.Errorf("could not write approvals file: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("could not save approvals file: %w", err)
	}

	return nil
}

func (s *Store) Get(name string) (Record, bool) {
	rec, ok := s.Plugins[name]
	return rec, ok
}

func (s *Store) Set(name string, rec Record) {
	s.Plugins[name] = rec
}

func (s *Store) Remove(name string) {
	delete(s.Plugins, name)
}

// SetRecord stores the approved permissions for a plugin.
func SetRecord(name string, rec Record) error {
	store, err := Load()
	if err != nil {
		return err
	}
	store.Set(name, rec)
	return Save(store)
}

// RemovePlugin deletes the approval record for a plugin, if present.
func RemovePlugin(name string) error {
	store, err := Load()
	if err != nil {
		return err
	}
	if _, ok := store.Get(name); !ok {
		return nil
	}
	store.Remove(name)
	return Save(store)
}

// AddAlwaysCommand remembers that the user always allows a command for a plugin.
func AddAlwaysCommand(name, command string) error {
	store, err := Load()
	if err != nil {
		return err
	}
	rec, ok := store.Get(name)
	if !ok {
		return fmt.Errorf("plugin %q has no approval record", name)
	}
	for _, existing := range rec.AlwaysCommands {
		if existing == command {
			return nil
		}
	}
	rec.AlwaysCommands = append(rec.AlwaysCommands, command)
	store.Set(name, rec)
	return Save(store)
}
