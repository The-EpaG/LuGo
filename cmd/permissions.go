package cmd

import (
	"fmt"
	"strings"

	"github.com/The-EpaG/Lugo/internal/approvals"
	"github.com/The-EpaG/Lugo/internal/manifest"
)

func hasPermissions(perms *manifest.Permissions) bool {
	if perms == nil {
		return false
	}
	return len(perms.Folders) > 0 || len(perms.Commands) > 0 || perms.Network
}

func formatPermissions(perms *manifest.Permissions) string {
	resolved, err := perms.Resolved()
	if err != nil {
		resolved = &manifest.Permissions{}
	}

	var lines []string
	if len(resolved.Folders) > 0 {
		lines = append(lines, "  folders:")
		for _, f := range resolved.Folders {
			lines = append(lines, fmt.Sprintf("    - %s (%s)", f.Path, f.Mode))
		}
	}
	if len(resolved.Commands) > 0 {
		lines = append(lines, "  commands:")
		for _, c := range resolved.Commands {
			lines = append(lines, fmt.Sprintf("    - %s", c))
		}
	}
	if resolved.Network {
		lines = append(lines, "  network: allowed")
	}
	if len(lines) == 0 {
		return "  (no permissions requested)"
	}
	return strings.Join(lines, "\n")
}

// promptPermissions displays the requested permissions and asks for approval.
// It returns the record to store but does not save it.
func promptPermissions(a *asker, autoYes bool, m *manifest.PluginManifest) (approvals.Record, error) {
	resolved, err := m.ResolvedPermissions()
	if err != nil {
		return approvals.Record{}, err
	}
	fingerprint, err := m.PermissionsFingerprint()
	if err != nil {
		return approvals.Record{}, err
	}

	rec := approvals.Record{Fingerprint: fingerprint, Permissions: resolved}

	if hasPermissions(m.Permissions) {
		fmt.Fprintf(a.Out, "Plugin %q requests the following permissions:\n%s\n", m.Name, formatPermissions(m.Permissions))
		if !autoYes {
			ok, err := a.confirm(fmt.Sprintf("Approve these permissions for plugin %q?", m.Name))
			if err != nil {
				return approvals.Record{}, err
			}
			if !ok {
				return approvals.Record{}, fmt.Errorf("permissions for plugin %q were not approved", m.Name)
			}
		}
	}

	return rec, nil
}

// approvePluginPermissions prompts (if needed) and saves the approval record.
func approvePluginPermissions(a *asker, autoYes bool, m *manifest.PluginManifest) (approvals.Record, error) {
	rec, err := promptPermissions(a, autoYes, m)
	if err != nil {
		return approvals.Record{}, err
	}
	if err := approvals.SetRecord(m.Name, rec); err != nil {
		return approvals.Record{}, fmt.Errorf("could not save approvals: %w", err)
	}
	return rec, nil
}

// ensurePermissionsApproved returns the stored approval if it matches the
// current manifest; otherwise it asks the user and stores the new approval.
func ensurePermissionsApproved(a *asker, m *manifest.PluginManifest) (approvals.Record, error) {
	fingerprint, err := m.PermissionsFingerprint()
	if err != nil {
		return approvals.Record{}, err
	}

	store, err := approvals.Load()
	if err != nil {
		return approvals.Record{}, err
	}
	if rec, ok := store.Get(m.Name); ok && rec.Fingerprint == fingerprint {
		return rec, nil
	}

	return approvePluginPermissions(a, false, m)
}

// confirmUpgradePermissions checks if an upgrade changes permissions and asks
// for approval before modifying the installed plugin.
func confirmUpgradePermissions(a *asker, autoYes bool, installed, remote *manifest.PluginManifest) error {
	newFingerprint, err := remote.PermissionsFingerprint()
	if err != nil {
		return err
	}

	store, err := approvals.Load()
	if err != nil {
		return err
	}

	var oldPerms *manifest.Permissions
	if rec, ok := store.Get(installed.Name); ok {
		if rec.Fingerprint == newFingerprint {
			return nil
		}
		oldPerms = rec.Permissions
	} else {
		oldPerms, err = installed.Permissions.Resolved()
		if err != nil {
			return err
		}
	}

	diff := manifest.DiffPermissions(oldPerms, remote.Permissions)
	if len(diff) == 0 {
		return nil
	}

	fmt.Fprintf(a.Out, "Upgrading plugin %q changes its permissions:\n", installed.Name)
	for _, line := range diff {
		fmt.Fprintf(a.Out, "  %s\n", line)
	}
	if autoYes {
		return nil
	}
	ok, err := a.confirm(fmt.Sprintf("Approve the new permissions for plugin %q?", installed.Name))
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("upgrade of plugin %q aborted: permissions not approved", installed.Name)
	}
	return nil
}

// saveApprovalAfterUpgrade stores the approval record for the upgraded plugin.
// Always-allowed commands are preserved only if the permissions are unchanged.
func saveApprovalAfterUpgrade(m *manifest.PluginManifest) error {
	resolved, err := m.ResolvedPermissions()
	if err != nil {
		return err
	}
	fingerprint, err := m.PermissionsFingerprint()
	if err != nil {
		return err
	}

	store, err := approvals.Load()
	if err != nil {
		return err
	}

	rec := approvals.Record{Fingerprint: fingerprint, Permissions: resolved}
	if old, ok := store.Get(m.Name); ok && old.Fingerprint == fingerprint {
		rec.AlwaysCommands = old.AlwaysCommands
	}

	return approvals.SetRecord(m.Name, rec)
}
