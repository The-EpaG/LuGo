package approvals

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/The-EpaG/Lugo/internal/manifest"
)

func setup(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
}

func TestStoreLifecycle(t *testing.T) {
	setup(t)

	store, err := Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if len(store.Plugins) != 0 {
		t.Fatalf("expected empty store, got %+v", store.Plugins)
	}

	rec := Record{
		Fingerprint: "fp1",
		Permissions: &manifest.Permissions{Commands: []string{"ffmpeg"}, Network: true},
	}
	if err := SetRecord("demo", rec); err != nil {
		t.Fatalf("SetRecord failed: %v", err)
	}

	path, err := FilePath()
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("approvals file missing: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("expected approvals file mode 0600, got %o", info.Mode().Perm())
	}
	if dirInfo, err := os.Stat(filepath.Dir(path)); err != nil || dirInfo.Mode().Perm() != 0700 {
		t.Fatalf("expected config dir mode 0700, got %v (err=%v)", dirInfo.Mode().Perm(), err)
	}

	store, err = Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	got, ok := store.Get("demo")
	if !ok || got.Fingerprint != "fp1" || got.Permissions == nil || !got.Permissions.Network {
		t.Fatalf("unexpected stored record: %+v (ok=%v)", got, ok)
	}

	if err := AddAlwaysCommand("demo", "ls"); err != nil {
		t.Fatalf("AddAlwaysCommand failed: %v", err)
	}
	if err := AddAlwaysCommand("demo", "ls"); err != nil {
		t.Fatalf("AddAlwaysCommand second call failed: %v", err)
	}
	store, _ = Load()
	got, _ = store.Get("demo")
	if len(got.AlwaysCommands) != 1 || got.AlwaysCommands[0] != "ls" {
		t.Fatalf("unexpected always commands: %+v", got.AlwaysCommands)
	}

	if err := RemovePlugin("demo"); err != nil {
		t.Fatalf("RemovePlugin failed: %v", err)
	}
	store, _ = Load()
	if _, ok := store.Get("demo"); ok {
		t.Fatal("expected record to be removed")
	}
	if err := RemovePlugin("demo"); err != nil {
		t.Fatalf("RemovePlugin on missing plugin should not fail: %v", err)
	}
}

func TestAddAlwaysCommandMissingPlugin(t *testing.T) {
	setup(t)
	if err := AddAlwaysCommand("missing", "ls"); err == nil {
		t.Fatal("expected error for missing approval record")
	}
}
