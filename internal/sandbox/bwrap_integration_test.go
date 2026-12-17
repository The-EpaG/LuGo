package sandbox

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/The-EpaG/LuGo/internal/manifest"
)

func bwrapUsable(t *testing.T) bool {
	t.Helper()
	if _, err := exec.LookPath("bwrap"); err != nil {
		return false
	}
	args := []string{"--unshare-all"}
	for _, path := range []string{"/usr", "/bin", "/lib", "/lib64"} {
		if _, err := os.Lstat(path); err == nil {
			args = append(args, "--ro-bind", path, path)
		}
	}
	args = append(args, "/bin/true")
	return exec.Command("bwrap", args...).Run() == nil
}

func TestBwrapSandboxConfinement(t *testing.T) {
	if !bwrapUsable(t) {
		t.Skip("bwrap not available or not usable in this environment")
	}

	pluginDir := t.TempDir()
	dataDir := t.TempDir()
	readDir := t.TempDir()
	secretDir := t.TempDir()

	readSecret := filepath.Join(readDir, "secret.txt")
	hiddenSecret := filepath.Join(secretDir, "secret.txt")
	if err := os.WriteFile(readSecret, []byte("GRANTED"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hiddenSecret, []byte("HIDDEN"), 0644); err != nil {
		t.Fatal(err)
	}

	script := fmt.Sprintf(`#!/bin/sh
if [ "$1" != "__exec" ]; then echo BADARGS; exit 9; fi
echo "HOME=$HOME LUGO_DATA=$LUGO_DATA"
cat %q && echo GRANTED_READ_OK
if cat %q >/dev/null 2>&1; then echo SECRET_VISIBLE; else echo SECRET_HIDDEN; fi
if touch %q 2>/dev/null; then echo PLUGIN_WRITABLE; else echo PLUGIN_READONLY; fi
if touch %q 2>/dev/null; then echo GRANTED_WRITABLE; else echo GRANTED_READONLY; fi
echo writeok > "$LUGO_DATA/out.txt" && echo DATA_WRITE_OK
cat /proc/net/dev
`,
		readSecret,
		hiddenSecret,
		filepath.Join(pluginDir, "x"),
		filepath.Join(readDir, "x"),
	)

	fakeLuGo := filepath.Join(t.TempDir(), "fake-lugo")
	if err := os.WriteFile(fakeLuGo, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}

	args, err := Args(Spec{
		PluginPath: pluginDir,
		DataDir:    dataDir,
		Folders:    []manifest.FolderPermission{{Path: readDir, Mode: manifest.FolderModeRead}},
	}, fakeLuGo)
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("bwrap", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("bwrap failed: %v\n%s", err, out)
	}
	text := string(out)

	for _, want := range []string{
		"HOME=/data LUGO_DATA=/data",
		"GRANTED_READ_OK",
		"SECRET_HIDDEN",
		"PLUGIN_READONLY",
		"GRANTED_READONLY",
		"DATA_WRITE_OK",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("output missing %q:\n%s", want, text)
		}
	}
	for _, bad := range []string{"SECRET_VISIBLE", "PLUGIN_WRITABLE", "GRANTED_WRITABLE"} {
		if strings.Contains(text, bad) {
			t.Fatalf("output unexpectedly contains %q:\n%s", bad, text)
		}
	}

	for _, line := range strings.Split(text, "\n") {
		if !strings.Contains(line, ":") || strings.Contains(line, "Inter-|") || strings.Contains(line, "face |") {
			continue
		}
		name := strings.TrimSpace(strings.Split(line, ":")[0])
		if name != "" && name != "lo" {
			t.Fatalf("unexpected network interface %q visible:\n%s", name, text)
		}
	}

	if _, err := os.Stat(filepath.Join(dataDir, "out.txt")); err != nil {
		t.Fatalf("expected /data write to be persisted on host: %v", err)
	}
}
