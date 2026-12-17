package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/The-EpaG/LuGo/internal/manifest"
)

func setGitIdentity(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_AUTHOR_NAME", "Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
}

func runGitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func createTemplateRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(`{"name":"LuGo-BasePlugin","version":"0.0.2","command":"lbp","description":"template","permissions":{"commands":["echo"],"network":true}}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte("Commands = { hello = function(args) return 0 end }\n"), 0644); err != nil {
		t.Fatal(err)
	}

	runGitCmd(t, dir, "init", "-b", "main")
	runGitCmd(t, dir, "add", "-A")
	runGitCmd(t, dir, "commit", "-m", "template commit")
	return dir
}

func TestCreatePlugin(t *testing.T) {
	setGitIdentity(t)
	template := createTemplateRepo(t)
	parent := t.TempDir()

	target, err := createPlugin("mio-plugin", parent, template)
	if err != nil {
		t.Fatalf("createPlugin failed: %v", err)
	}
	if target != filepath.Join(parent, "mio-plugin") {
		t.Fatalf("unexpected target %q", target)
	}

	m, err := manifest.Read(target)
	if err != nil {
		t.Fatalf("manifest.Read failed: %v", err)
	}
	if m.Name != "mio-plugin" || m.Command() != "mio-plugin" || m.Version != "0.0.2" {
		t.Fatalf("unexpected manifest: %+v (command %q)", m, m.Command())
	}
	if m.Description == "" {
		t.Fatal("expected a default description")
	}
	if m.Permissions != nil {
		t.Fatalf("expected template permissions not to be copied, got %+v", m.Permissions)
	}

	if _, err := os.Stat(filepath.Join(target, "main.lua")); err != nil {
		t.Fatalf("main.lua missing: %v", err)
	}

	log := runGitCmd(t, target, "log", "--oneline")
	if strings.Count(strings.TrimSpace(log), "\n") != 0 || !strings.Contains(log, "Initial commit") {
		t.Fatalf("expected exactly one Initial commit, got %q", log)
	}

	cmd := exec.Command("git", "config", "--get", "remote.origin.url")
	cmd.Dir = target
	if out, err := cmd.CombinedOutput(); err == nil {
		t.Fatalf("expected no origin remote from template, got %q", out)
	}

	status := runGitCmd(t, target, "status", "--short")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("expected clean working tree, got %q", status)
	}
}

func TestCreatePluginRejectsInvalidName(t *testing.T) {
	setGitIdentity(t)
	template := createTemplateRepo(t)
	if _, err := createPlugin("../evil", t.TempDir(), template); err == nil {
		t.Fatal("expected invalid name to be rejected")
	}
}

func TestCreatePluginRejectsNonEmptyDestination(t *testing.T) {
	setGitIdentity(t)
	template := createTemplateRepo(t)
	parent := t.TempDir()
	existing := filepath.Join(parent, "mio-plugin")
	if err := os.MkdirAll(existing, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(existing, "file.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := createPlugin("mio-plugin", parent, template); err == nil {
		t.Fatal("expected non-empty destination to be rejected")
	}
}

func TestCreatePluginAcceptsEmptyDestination(t *testing.T) {
	setGitIdentity(t)
	template := createTemplateRepo(t)
	parent := t.TempDir()
	existing := filepath.Join(parent, "mio-plugin")
	if err := os.MkdirAll(existing, 0755); err != nil {
		t.Fatal(err)
	}

	if _, err := createPlugin("mio-plugin", parent, template); err != nil {
		t.Fatalf("createPlugin failed on empty destination: %v", err)
	}
}
