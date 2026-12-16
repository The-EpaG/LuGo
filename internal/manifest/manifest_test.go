package manifest

import (
	"os"
	"path/filepath"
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
		name    string
		manifest PluginManifest
		wantErr bool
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
