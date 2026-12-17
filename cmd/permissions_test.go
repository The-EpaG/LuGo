package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/The-EpaG/LuGo/internal/approvals"
	"github.com/The-EpaG/LuGo/internal/manifest"
)

func setupCmdTest(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("HOME", "/home/tester")
}

func demoManifestWithPermissions() *manifest.PluginManifest {
	return &manifest.PluginManifest{
		Name:    "demo",
		Version: "1.0.0",
		Permissions: &manifest.Permissions{
			Folders:  []manifest.FolderPermission{{Path: "~/audio", Mode: manifest.FolderModeRead}},
			Commands: []string{"ffmpeg"},
			Network:  true,
		},
	}
}

func TestPromptPermissionsAcceptAndRefuse(t *testing.T) {
	setupCmdTest(t)
	m := demoManifestWithPermissions()

	var out bytes.Buffer
	a := &asker{In: strings.NewReader("y\n"), Out: &out, RequireTTY: false}
	rec, err := promptPermissions(a, false, m)
	if err != nil {
		t.Fatalf("promptPermissions failed: %v", err)
	}
	if rec.Fingerprint == "" || rec.Permissions == nil {
		t.Fatalf("unexpected record: %+v", rec)
	}
	text := out.String()
	for _, want := range []string{
		"Plugin \"demo\" requests the following permissions:",
		"/home/tester/audio (read)",
		"ffmpeg",
		"network: allowed",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("prompt output missing %q:\n%s", want, text)
		}
	}

	if store, err := approvals.Load(); err != nil || len(store.Plugins) != 0 {
		t.Fatalf("promptPermissions should not save approvals (err=%v, plugins=%v)", err, store)
	}

	a2 := &asker{In: strings.NewReader("n\n"), Out: &bytes.Buffer{}, RequireTTY: false}
	if _, err := promptPermissions(a2, false, m); err == nil || !strings.Contains(err.Error(), "not approved") {
		t.Fatalf("expected refusal error, got %v", err)
	}
}

func TestPromptPermissionsNonInteractiveWithoutYes(t *testing.T) {
	setupCmdTest(t)
	m := demoManifestWithPermissions()

	a := &asker{In: &bytes.Buffer{}, Out: &bytes.Buffer{}, RequireTTY: true}
	if _, err := promptPermissions(a, false, m); err == nil || !strings.Contains(err.Error(), "confirmation required") {
		t.Fatalf("expected confirmation required error, got %v", err)
	}

	a2 := &asker{In: &bytes.Buffer{}, Out: &bytes.Buffer{}, RequireTTY: true}
	if _, err := promptPermissions(a2, true, m); err != nil {
		t.Fatalf("autoYes should bypass prompt: %v", err)
	}
}

func TestPromptPermissionsNoPermissionsSkipsPrompt(t *testing.T) {
	setupCmdTest(t)
	m := &manifest.PluginManifest{Name: "plain", Version: "1.0.0"}

	a := &asker{In: &bytes.Buffer{}, Out: &bytes.Buffer{}, RequireTTY: true}
	rec, err := promptPermissions(a, false, m)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if hasPermissions(m.Permissions) {
		t.Fatal("expected no permissions")
	}
	if rec.Fingerprint == "" {
		t.Fatal("expected fingerprint for empty permissions")
	}
}

func TestEnsurePermissionsApprovedPromptsOnlyOnce(t *testing.T) {
	setupCmdTest(t)
	m := demoManifestWithPermissions()

	a := &asker{In: strings.NewReader("y\n"), Out: &bytes.Buffer{}, RequireTTY: false}
	if _, err := ensurePermissionsApproved(a, m); err != nil {
		t.Fatalf("first approval failed: %v", err)
	}

	// Second call must not prompt: empty input with TTY requirement would fail.
	a2 := &asker{In: &bytes.Buffer{}, Out: &bytes.Buffer{}, RequireTTY: true}
	rec, err := ensurePermissionsApproved(a2, m)
	if err != nil {
		t.Fatalf("expected stored approval to be reused: %v", err)
	}
	if rec.Fingerprint == "" {
		t.Fatal("expected fingerprint")
	}

	// Changed permissions must trigger a new prompt.
	changed := demoManifestWithPermissions()
	changed.Permissions.Folders[0].Mode = manifest.FolderModeReadWrite
	a3 := &asker{In: strings.NewReader("y\n"), Out: &bytes.Buffer{}, RequireTTY: false}
	if _, err := ensurePermissionsApproved(a3, changed); err != nil {
		t.Fatalf("re-approval after change failed: %v", err)
	}
}

func TestConfirmUpgradePermissions(t *testing.T) {
	setupCmdTest(t)

	installed := &manifest.PluginManifest{Name: "demo", Version: "1.0.0"}
	if err := saveApprovalAfterUpgrade(installed); err != nil {
		t.Fatal(err)
	}

	remote := demoManifestWithPermissions()
	remote.Version = "2.0.0"

	var out bytes.Buffer
	a := &asker{In: strings.NewReader("y\n"), Out: &out, RequireTTY: false}
	if err := confirmUpgradePermissions(a, false, installed, remote); err != nil {
		t.Fatalf("confirmUpgradePermissions failed: %v", err)
	}
	for _, want := range []string{
		"changes its permissions",
		"+ folder /home/tester/audio (read)",
		"+ command ffmpeg",
		"+ network",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("upgrade prompt missing %q:\n%s", want, out.String())
		}
	}

	aNo := &asker{In: strings.NewReader("n\n"), Out: &bytes.Buffer{}, RequireTTY: false}
	if err := confirmUpgradePermissions(aNo, false, installed, remote); err == nil || !strings.Contains(err.Error(), "aborted") {
		t.Fatalf("expected aborted error, got %v", err)
	}

	aYes := &asker{In: &bytes.Buffer{}, Out: &bytes.Buffer{}, RequireTTY: true}
	if err := confirmUpgradePermissions(aYes, true, installed, remote); err != nil {
		t.Fatalf("autoYes upgrade failed: %v", err)
	}

	// Same permissions as the stored approval: no prompt.
	store, err := approvals.Load()
	if err != nil {
		t.Fatal(err)
	}
	if store.Plugins["demo"].Fingerprint == "" {
		t.Fatal("missing stored record")
	}
}

func TestConfirmUpgradePermissionsUnchangedSkipsPrompt(t *testing.T) {
	setupCmdTest(t)
	m := demoManifestWithPermissions()
	if err := saveApprovalAfterUpgrade(m); err != nil {
		t.Fatal(err)
	}

	a := &asker{In: &bytes.Buffer{}, Out: &bytes.Buffer{}, RequireTTY: true}
	if err := confirmUpgradePermissions(a, false, m, m); err != nil {
		t.Fatalf("unexpected prompt for unchanged permissions: %v", err)
	}
}

func TestSaveApprovalAfterUpgradePreservesAlwaysCommands(t *testing.T) {
	setupCmdTest(t)
	m := demoManifestWithPermissions()
	if err := saveApprovalAfterUpgrade(m); err != nil {
		t.Fatal(err)
	}
	if err := approvals.AddAlwaysCommand(m.Name, "ls"); err != nil {
		t.Fatal(err)
	}

	// Same permissions: always commands preserved.
	if err := saveApprovalAfterUpgrade(m); err != nil {
		t.Fatal(err)
	}
	store, _ := approvals.Load()
	rec, _ := store.Get(m.Name)
	if len(rec.AlwaysCommands) != 1 || rec.AlwaysCommands[0] != "ls" {
		t.Fatalf("expected always commands preserved, got %v", rec.AlwaysCommands)
	}

	// Changed permissions: always commands cleared.
	changed := demoManifestWithPermissions()
	changed.Version = "2.0.0"
	changed.Permissions.Network = false
	if err := saveApprovalAfterUpgrade(changed); err != nil {
		t.Fatal(err)
	}
	store, _ = approvals.Load()
	rec, _ = store.Get(m.Name)
	if len(rec.AlwaysCommands) != 0 {
		t.Fatalf("expected always commands cleared after permission change, got %v", rec.AlwaysCommands)
	}
}
