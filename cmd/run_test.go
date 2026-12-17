package cmd

import (
	"path/filepath"
	"testing"

	"github.com/The-EpaG/LuGo/internal/manifest"
)

func TestBuildFolderMounts(t *testing.T) {
	existing := t.TempDir()
	extra := t.TempDir()
	missing := filepath.Join(t.TempDir(), "does-not-exist")

	base := &manifest.Permissions{Folders: []manifest.FolderPermission{
		{Path: existing, Mode: manifest.FolderModeRead},
		{Path: missing, Mode: manifest.FolderModeRead},
	}}

	mounts, err := buildFolderMounts(base, []string{extra}, []string{existing})
	if err != nil {
		t.Fatalf("buildFolderMounts failed: %v", err)
	}

	got := map[string]string{}
	for _, m := range mounts {
		got[m.Path] = m.Mode
	}
	if got[existing] != manifest.FolderModeReadWrite {
		t.Fatalf("expected CLI --write to override read mode, got %q", got[existing])
	}
	if got[extra] != manifest.FolderModeRead {
		t.Fatalf("expected read mode for --read folder, got %q", got[extra])
	}
	if _, ok := got[missing]; ok {
		t.Fatalf("expected missing manifest folder to be skipped: %v", mounts)
	}

	if _, err := buildFolderMounts(nil, []string{missing}, nil); err == nil {
		t.Fatal("expected missing CLI --read folder to be an error")
	}
	if _, err := buildFolderMounts(nil, []string{"/"}, nil); err == nil {
		t.Fatal("expected filesystem root grant to be rejected")
	}
}
