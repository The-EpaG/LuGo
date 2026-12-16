package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	FolderModeRead      = "read"
	FolderModeReadWrite = "read-write"
)

type FolderPermission struct {
	Path string `json:"path"`
	Mode string `json:"mode"`
}

type Permissions struct {
	Folders  []FolderPermission `json:"folders,omitempty"`
	Commands []string           `json:"commands,omitempty"`
	Network  bool               `json:"network,omitempty"`
}

type PluginManifest struct {
	Name           string          `json:"name"`
	Version        string          `json:"version"`
	CommandName    *string         `json:"command"`
	Description    string          `json:"description,omitempty"`
	Author         string          `json:"author,omitempty"`
	Permissions    *Permissions    `json:"permissions,omitempty"`
	Path           *string         `json:"-"`
	NewVersion     string          `json:"-"`
	NewTag         string          `json:"-"`
	RemoteManifest *PluginManifest `json:"-"`
	Local          bool            `json:"-"`
	LinkTarget     string          `json:"-"`
}

const MANIFEST_FILE_NAME = "manifest.json"

var commandNamePattern = regexp.MustCompile(`^[A-Za-z0-9._+-]+$`)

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

	if m.Permissions != nil {
		if err := m.Permissions.Validate(); err != nil {
			return fmt.Errorf("plugin %q: %w", m.Name, err)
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

// ResolveFolderPath expands ~ and $HOME prefixes and rejects relative paths.
func ResolveFolderPath(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("empty folder path")
	}

	var expanded string
	switch {
	case path == "~" || strings.HasPrefix(path, "~/"):
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("could not determine home directory: %w", err)
		}
		if path == "~" {
			expanded = home
		} else {
			expanded = filepath.Join(home, path[2:])
		}
	case path == "$HOME" || strings.HasPrefix(path, "$HOME/"):
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("could not determine home directory: %w", err)
		}
		if path == "$HOME" {
			expanded = home
		} else {
			expanded = filepath.Join(home, strings.TrimPrefix(path, "$HOME/"))
		}
	case filepath.IsAbs(path):
		expanded = path
	default:
		return "", fmt.Errorf("folder path %q must be absolute or start with ~ or $HOME", path)
	}

	return filepath.Clean(expanded), nil
}

func (p *Permissions) Validate() error {
	seenFolders := map[string]bool{}
	for _, folder := range p.Folders {
		if _, err := ResolveFolderPath(folder.Path); err != nil {
			return fmt.Errorf("invalid folder permission: %w", err)
		}
		if folder.Mode != FolderModeRead && folder.Mode != FolderModeReadWrite {
			return fmt.Errorf("invalid folder mode %q for %q: must be %q or %q", folder.Mode, folder.Path, FolderModeRead, FolderModeReadWrite)
		}
		resolved, _ := ResolveFolderPath(folder.Path)
		if seenFolders[resolved] {
			return fmt.Errorf("duplicate folder permission for %q", folder.Path)
		}
		seenFolders[resolved] = true
	}

	seenCommands := map[string]bool{}
	for _, command := range p.Commands {
		if !commandNamePattern.MatchString(command) {
			return fmt.Errorf("invalid command name %q: only letters, digits and . _ + - are allowed", command)
		}
		if seenCommands[command] {
			return fmt.Errorf("duplicate command permission %q", command)
		}
		seenCommands[command] = true
	}

	return nil
}

// Resolved returns a canonical copy with folder paths expanded and sorted.
func (p *Permissions) Resolved() (*Permissions, error) {
	resolved := &Permissions{}
	if p == nil {
		return resolved, nil
	}

	resolved.Network = p.Network
	resolved.Commands = append([]string(nil), p.Commands...)
	sort.Strings(resolved.Commands)

	for _, folder := range p.Folders {
		path, err := ResolveFolderPath(folder.Path)
		if err != nil {
			return nil, err
		}
		resolved.Folders = append(resolved.Folders, FolderPermission{Path: path, Mode: folder.Mode})
	}
	sort.Slice(resolved.Folders, func(i, j int) bool {
		return resolved.Folders[i].Path < resolved.Folders[j].Path
	})

	return resolved, nil
}

func (p *Permissions) Fingerprint() (string, error) {
	resolved, err := p.Resolved()
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(resolved)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func (m *PluginManifest) ResolvedPermissions() (*Permissions, error) {
	return m.Permissions.Resolved()
}

func (m *PluginManifest) PermissionsFingerprint() (string, error) {
	return m.Permissions.Fingerprint()
}

// DiffPermissions returns a human-readable list of differences between two
// canonical (resolved) permission sets.
func DiffPermissions(oldPerms, newPerms *Permissions) []string {
	oldResolved, err := oldPerms.Resolved()
	if err != nil {
		oldResolved = &Permissions{}
	}
	newResolved, err := newPerms.Resolved()
	if err != nil {
		newResolved = &Permissions{}
	}

	var diff []string

	oldFolders := map[string]string{}
	for _, f := range oldResolved.Folders {
		oldFolders[f.Path] = f.Mode
	}
	newFolders := map[string]string{}
	for _, f := range newResolved.Folders {
		newFolders[f.Path] = f.Mode
	}

	var folderPaths []string
	for path := range oldFolders {
		folderPaths = append(folderPaths, path)
	}
	for path := range newFolders {
		if _, ok := oldFolders[path]; !ok {
			folderPaths = append(folderPaths, path)
		}
	}
	sort.Strings(folderPaths)

	for _, path := range folderPaths {
		oldMode, inOld := oldFolders[path]
		newMode, inNew := newFolders[path]
		switch {
		case !inOld && inNew:
			diff = append(diff, fmt.Sprintf("+ folder %s (%s)", path, newMode))
		case inOld && !inNew:
			diff = append(diff, fmt.Sprintf("- folder %s (%s)", path, oldMode))
		case oldMode != newMode:
			diff = append(diff, fmt.Sprintf("~ folder %s (%s -> %s)", path, oldMode, newMode))
		}
	}

	oldCommands := map[string]bool{}
	for _, c := range oldResolved.Commands {
		oldCommands[c] = true
	}
	newCommands := map[string]bool{}
	for _, c := range newResolved.Commands {
		newCommands[c] = true
	}
	var commandNames []string
	for c := range oldCommands {
		commandNames = append(commandNames, c)
	}
	for c := range newCommands {
		if !oldCommands[c] {
			commandNames = append(commandNames, c)
		}
	}
	sort.Strings(commandNames)
	for _, c := range commandNames {
		if !oldCommands[c] {
			diff = append(diff, fmt.Sprintf("+ command %s", c))
		} else if !newCommands[c] {
			diff = append(diff, fmt.Sprintf("- command %s", c))
		}
	}

	if !oldResolved.Network && newResolved.Network {
		diff = append(diff, "+ network")
	} else if oldResolved.Network && !newResolved.Network {
		diff = append(diff, "- network")
	}

	return diff
}
