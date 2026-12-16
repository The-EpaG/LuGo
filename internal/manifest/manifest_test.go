package manifest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseAndCommand(t *testing.T) {
	m, err := Parse([]byte(`{"name":"demo","version":"0.1.0","command":"dm"}`))
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if m.Name != "demo" || m.Version != "0.1.0" || m.Command() != "dm" {
		t.Fatalf("unexpected manifest: %+v (command %q)", m, m.Command())
	}
}

func TestCommandDefaultsToName(t *testing.T) {
	m, err := Parse([]byte(`{"name":"demo","version":"0.1.0"}`))
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if m.Command() != "demo" {
		t.Fatalf("expected command %q, got %q", "demo", m.Command())
	}
}

func TestValidate(t *testing.T) {
	validCommand := "ok"
	emptyCommand := "  "
	badCommand := "two words"

	tests := []struct {
		name     string
		manifest PluginManifest
		wantErr  bool
	}{
		{"valid", PluginManifest{Name: "demo", Version: "1.0.0", CommandName: &validCommand}, false},
		{"empty name", PluginManifest{Name: "", Version: "1.0.0"}, true},
		{"dot name", PluginManifest{Name: ".", Version: "1.0.0"}, true},
		{"dotdot name", PluginManifest{Name: "..", Version: "1.0.0"}, true},
		{"slash in name", PluginManifest{Name: "../evil", Version: "1.0.0"}, true},
		{"backslash in name", PluginManifest{Name: `a\b`, Version: "1.0.0"}, true},
		{"empty version", PluginManifest{Name: "demo", Version: "  "}, true},
		{"empty command", PluginManifest{Name: "demo", Version: "1.0.0", CommandName: &emptyCommand}, true},
		{"command with spaces", PluginManifest{Name: "demo", Version: "1.0.0", CommandName: &badCommand}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.manifest.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestRead(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, MANIFEST_FILE_NAME), []byte(`{"name":"demo","version":"0.1.0"}`), 0644); err != nil {
		t.Fatal(err)
	}

	m, err := Read(dir)
	if err != nil {
		t.Fatalf("Read returned error: %v", err)
	}
	if m.Name != "demo" {
		t.Fatalf("unexpected name %q", m.Name)
	}

	if err := os.WriteFile(filepath.Join(dir, MANIFEST_FILE_NAME), []byte(`{"name":"../evil","version":"0.1.0"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(dir); err == nil {
		t.Fatal("expected Read to reject invalid manifest")
	}
}

func TestIsUpgradable(t *testing.T) {
	m := PluginManifest{Version: "0.1.0", NewVersion: "0.2.0"}
	if !m.IsUpgradable() {
		t.Fatal("expected manifest to be upgradable")
	}
	m.NewVersion = "0.1.0"
	if m.IsUpgradable() {
		t.Fatal("expected manifest not to be upgradable")
	}
}

func TestResolveFolderPath(t *testing.T) {
	t.Setenv("HOME", "/home/tester")

	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"/etc/alsa", "/etc/alsa", false},
		{"~/Music/", "/home/tester/Music", false},
		{"~", "/home/tester", false},
		{"$HOME/.config/pulse", "/home/tester/.config/pulse", false},
		{"relative/path", "", true},
		{"", "", true},
	}

	for _, tt := range tests {
		got, err := ResolveFolderPath(tt.in)
		if (err != nil) != tt.wantErr {
			t.Fatalf("ResolveFolderPath(%q) error = %v, wantErr %v", tt.in, err, tt.wantErr)
		}
		if !tt.wantErr && got != tt.want {
			t.Fatalf("ResolveFolderPath(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestPermissionsValidate(t *testing.T) {
	t.Setenv("HOME", "/home/tester")

	valid := &Permissions{
		Folders:  []FolderPermission{{Path: "/etc/alsa", Mode: FolderModeRead}, {Path: "~/Music", Mode: FolderModeReadWrite}},
		Commands: []string{"ffmpeg", "pactl"},
		Network:  true,
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid permissions rejected: %v", err)
	}

	bad := []*Permissions{
		{Folders: []FolderPermission{{Path: "relative", Mode: FolderModeRead}}},
		{Folders: []FolderPermission{{Path: "/tmp", Mode: "write"}}},
		{Folders: []FolderPermission{{Path: "/tmp", Mode: FolderModeRead}, {Path: "/tmp/", Mode: FolderModeReadWrite}}},
		{Commands: []string{"two words"}},
		{Commands: []string{"../evil"}},
		{Commands: []string{""}},
		{Commands: []string{"ffmpeg", "ffmpeg"}},
	}
	for i, p := range bad {
		if err := p.Validate(); err == nil {
			t.Fatalf("case %d: expected invalid permissions to be rejected", i)
		}
	}
}

func TestPermissionsFingerprint(t *testing.T) {
	t.Setenv("HOME", "/home/tester")

	a := &Permissions{
		Folders:  []FolderPermission{{Path: "~/b", Mode: FolderModeRead}, {Path: "/a", Mode: FolderModeReadWrite}},
		Commands: []string{"b", "a"},
	}
	b := &Permissions{
		Folders:  []FolderPermission{{Path: "/a", Mode: FolderModeReadWrite}, {Path: "$HOME/b", Mode: FolderModeRead}},
		Commands: []string{"a", "b"},
	}
	fa, err := a.Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	fb, err := b.Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	if fa != fb {
		t.Fatalf("expected same fingerprint for equivalent permissions: %s != %s", fa, fb)
	}

	c := &Permissions{Folders: []FolderPermission{{Path: "/a", Mode: FolderModeRead}}, Commands: []string{"a", "b"}}
	fc, _ := c.Fingerprint()
	if fa == fc {
		t.Fatal("expected different fingerprint for different permissions")
	}

	var nilPerms *Permissions
	empty := &Permissions{}
	fnil, err := nilPerms.Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	fempty, err := empty.Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	if fnil != fempty {
		t.Fatal("expected nil and empty permissions to have same fingerprint")
	}
}

func TestDiffPermissions(t *testing.T) {
	t.Setenv("HOME", "/home/tester")

	oldPerms := &Permissions{
		Folders:  []FolderPermission{{Path: "/a", Mode: FolderModeRead}, {Path: "/b", Mode: FolderModeRead}},
		Commands: []string{"old"},
	}
	newPerms := &Permissions{
		Folders:  []FolderPermission{{Path: "/a", Mode: FolderModeReadWrite}, {Path: "/c", Mode: FolderModeRead}},
		Commands: []string{"old", "new"},
		Network:  true,
	}

	diff := DiffPermissions(oldPerms, newPerms)
	joined := strings.Join(diff, "\n")
	for _, want := range []string{
		"~ folder /a (read -> read-write)",
		"- folder /b (read)",
		"+ folder /c (read)",
		"+ command new",
		"+ network",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("diff missing %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "command old") {
		t.Fatalf("diff should not mention unchanged command:\n%s", joined)
	}

	if got := DiffPermissions(oldPerms, oldPerms); len(got) != 0 {
		t.Fatalf("expected empty diff, got %v", got)
	}
}
