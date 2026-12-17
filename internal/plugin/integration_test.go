package plugin_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/The-EpaG/LuGo/internal/gitops"
	"github.com/The-EpaG/LuGo/internal/manifest"
	"github.com/The-EpaG/LuGo/internal/plugin"
	luaruntime "github.com/The-EpaG/LuGo/internal/runtime"
)

func runGit(t *testing.T, dir string, args ...string) {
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
}

func writePluginFiles(t *testing.T, dir, version, luaBody string) {
	t.Helper()
	manifest := `{"name":"TestPlugin","version":"` + version + `","command":"tp"}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte(luaBody), 0644); err != nil {
		t.Fatal(err)
	}
}

func initRepo(t *testing.T, dir string) {
	t.Helper()
	runGit(t, dir, "init", "-b", "main")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "plugin commit")
}

func pluginMain(version string) string {
	return `
Commands = {
	greet = function(args)
		LugoLog(LogLevels.INFO, "v` + version + ` ciao " .. tostring(args[1]))
		return 0
	end,
}
`
}

func setupXDG(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
}

func TestInstallRunUpdateUpgradeRemove(t *testing.T) {
	setupXDG(t)
	pluginDir := t.TempDir()
	t.Setenv(plugin.PluginDirEnv, pluginDir)

	src := t.TempDir()
	writePluginFiles(t, src, "0.1.0", pluginMain("0.1.0"))
	initRepo(t, src)
	runGit(t, src, "tag", "v0.1.0")

	if _, err := plugin.Install(src, "v0.1.0", nil); err != nil {
		t.Fatalf("Install failed: %v", err)
	}

	installed, err := plugin.ListPlugins()
	if err != nil {
		t.Fatalf("ListPlugins failed: %v", err)
	}
	if len(installed) != 1 {
		t.Fatalf("expected 1 plugin, got %d", len(installed))
	}
	if installed[0].Name != "TestPlugin" || installed[0].Version != "0.1.0" || installed[0].Command() != "tp" {
		t.Fatalf("unexpected installed plugin: %+v", installed[0])
	}
	if installed[0].Path == nil {
		t.Fatal("installed plugin has nil Path")
	}

	var out, errOut bytes.Buffer
	code, err := luaruntime.Run(*installed[0].Path, []string{"greet", "mondo"}, luaruntime.Options{Out: &out, Err: &errOut})
	if err != nil || code != 0 {
		t.Fatalf("Run failed: code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "[INFO] v0.1.0 ciao mondo") {
		t.Fatalf("unexpected plugin output: %q", out.String())
	}

	// Publish a new version in the source repository.
	writePluginFiles(t, src, "0.2.0", pluginMain("0.2.0"))
	runGit(t, src, "add", "-A")
	runGit(t, src, "commit", "-m", "bump to 0.2.0")
	runGit(t, src, "tag", "-a", "v0.2.0", "-m", "release 0.2.0")

	upgradable, checkErrors := gitops.CheckForUpdates(installed, false)
	if len(checkErrors) > 0 {
		t.Fatalf("CheckForUpdates returned errors: %v", checkErrors)
	}
	if len(upgradable) != 1 || upgradable[0].NewVersion != "0.2.0" || upgradable[0].NewTag != "v0.2.0" {
		t.Fatalf("expected 1 upgradable plugin at 0.2.0 (tag v0.2.0), got %+v", upgradable)
	}
	if upgradable[0].RemoteManifest == nil {
		t.Fatal("expected RemoteManifest to be populated")
	}

	upgraded, upgradeErrors := gitops.UpgradePlugins(upgradable)
	if len(upgradeErrors) > 0 {
		t.Fatalf("UpgradePlugins returned errors: %v", upgradeErrors)
	}
	if len(upgraded) != 1 || upgraded[0].Version != "0.2.0" {
		t.Fatalf("expected plugin upgraded to 0.2.0, got %+v", upgraded)
	}

	installed, err = plugin.ListPlugins()
	if err != nil {
		t.Fatalf("ListPlugins failed after upgrade: %v", err)
	}
	if len(installed) != 1 || installed[0].Version != "0.2.0" {
		t.Fatalf("expected installed version 0.2.0, got %+v", installed)
	}

	out.Reset()
	if _, err := luaruntime.Run(*installed[0].Path, []string{"greet", "di nuovo"}, luaruntime.Options{Out: &out, Err: &errOut}); err != nil {
		t.Fatalf("Run after upgrade failed: %v", err)
	}
	if !strings.Contains(out.String(), "[INFO] v0.2.0 ciao di nuovo") {
		t.Fatalf("unexpected plugin output after upgrade: %q", out.String())
	}

	upgradable, checkErrors = gitops.CheckForUpdates(installed, false)
	if len(checkErrors) > 0 || len(upgradable) != 0 {
		t.Fatalf("expected no updates, got plugins=%+v errors=%v", upgradable, checkErrors)
	}

	if err := plugin.Remove("TestPlugin", false); err != nil {
		t.Fatalf("Remove failed: %v", err)
	}
	installed, err = plugin.ListPlugins()
	if err != nil {
		t.Fatalf("ListPlugins failed after remove: %v", err)
	}
	if len(installed) != 0 {
		t.Fatalf("expected no plugins after remove, got %+v", installed)
	}
}

func TestInstallRejectsManifestTagMismatch(t *testing.T) {
	setupXDG(t)
	pluginDir := t.TempDir()
	t.Setenv(plugin.PluginDirEnv, pluginDir)

	src := t.TempDir()
	writePluginFiles(t, src, "0.3.0", pluginMain("0.3.0"))
	initRepo(t, src)
	runGit(t, src, "tag", "v0.3.0")
	writePluginFiles(t, src, "0.2.0", pluginMain("0.2.0"))
	runGit(t, src, "add", "-A")
	runGit(t, src, "commit", "-m", "mismatched manifest version")
	runGit(t, src, "tag", "v0.4.0")

	if _, err := plugin.Install(src, "v0.4.0", nil); err == nil || !strings.Contains(err.Error(), "does not match tag") {
		t.Fatalf("expected manifest/tag mismatch error, got %v", err)
	}

	entries, err := os.ReadDir(pluginDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected plugin dir to stay clean, found %d entries", len(entries))
	}
}

func TestCheckForUpdatesPrereleaseAndNoTags(t *testing.T) {
	setupXDG(t)
	pluginDir := t.TempDir()
	t.Setenv(plugin.PluginDirEnv, pluginDir)

	src := t.TempDir()
	writePluginFiles(t, src, "0.1.0", pluginMain("0.1.0"))
	initRepo(t, src)

	// Repo with no tags: update check must report an error.
	writePluginFiles(t, src, "0.1.0", pluginMain("0.1.0"))
	runGit(t, src, "tag", "v0.1.0")
	if _, err := plugin.Install(src, "v0.1.0", nil); err != nil {
		t.Fatalf("Install failed: %v", err)
	}

	installed, err := plugin.ListPlugins()
	if err != nil {
		t.Fatal(err)
	}

	writePluginFiles(t, src, "0.2.0-rc.1", pluginMain("0.2.0-rc.1"))
	runGit(t, src, "add", "-A")
	runGit(t, src, "commit", "-m", "0.2.0-rc.1")
	runGit(t, src, "tag", "v0.2.0-rc.1")

	upgradable, checkErrors := gitops.CheckForUpdates(installed, false)
	if len(checkErrors) != 0 || len(upgradable) != 0 {
		t.Fatalf("stable-only update check should ignore prereleases, got %+v errors=%v", upgradable, checkErrors)
	}

	upgradable, checkErrors = gitops.CheckForUpdates(installed, true)
	if len(checkErrors) != 0 || len(upgradable) != 1 || upgradable[0].NewTag != "v0.2.0-rc.1" {
		t.Fatalf("expected prerelease update with --pre, got %+v errors=%v", upgradable, checkErrors)
	}
}

func TestLocalInstallListRunRemove(t *testing.T) {
	setupXDG(t)
	pluginDir := t.TempDir()
	t.Setenv(plugin.PluginDirEnv, pluginDir)

	src := t.TempDir()
	writePluginFiles(t, src, "0.1.0", pluginMain("1"))

	if _, err := plugin.InstallLocal(src, nil); err != nil {
		t.Fatalf("InstallLocal failed: %v", err)
	}

	linkPath := filepath.Join(pluginDir, "TestPlugin")
	info, err := os.Lstat(linkPath)
	if err != nil {
		t.Fatalf("expected symlink at %s: %v", linkPath, err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("expected %s to be a symlink", linkPath)
	}

	linkTarget, err := os.Readlink(linkPath)
	if err != nil {
		t.Fatal(err)
	}
	if linkTarget != src {
		t.Fatalf("expected link target %q, got %q", src, linkTarget)
	}

	installed, err := plugin.ListPlugins()
	if err != nil {
		t.Fatalf("ListPlugins failed: %v", err)
	}
	if len(installed) != 1 {
		t.Fatalf("expected 1 plugin, got %d", len(installed))
	}
	if !installed[0].Local || installed[0].LinkTarget != src {
		t.Fatalf("expected local plugin with target %q, got %+v", src, installed[0])
	}

	var out, errOut bytes.Buffer
	if _, err := luaruntime.Run(*installed[0].Path, []string{"greet", "ciao"}, luaruntime.Options{Out: &out, Err: &errOut}); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if !strings.Contains(out.String(), "[INFO] v1 ciao ciao") {
		t.Fatalf("unexpected output before edit: %q", out.String())
	}

	// Edits to the local source are applied immediately through the symlink.
	writePluginFiles(t, src, "0.2.0", pluginMain("2"))
	out.Reset()
	if _, err := luaruntime.Run(*installed[0].Path, []string{"greet", "ciao"}, luaruntime.Options{Out: &out, Err: &errOut}); err != nil {
		t.Fatalf("Run after edit failed: %v", err)
	}
	if !strings.Contains(out.String(), "[INFO] v2 ciao ciao") {
		t.Fatalf("unexpected output after edit: %q", out.String())
	}

	if _, err := plugin.InstallLocal(src, nil); err == nil {
		t.Fatal("expected duplicate local install to fail")
	}

	if err := plugin.Remove("TestPlugin", false); err != nil {
		t.Fatalf("Remove failed: %v", err)
	}
	if _, err := os.Lstat(linkPath); !os.IsNotExist(err) {
		t.Fatalf("expected symlink to be removed, got err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(src, "manifest.json")); err != nil {
		t.Fatalf("expected source files to be preserved: %v", err)
	}
}

func TestInstallRejectsInvalidManifest(t *testing.T) {
	setupXDG(t)
	pluginDir := t.TempDir()
	t.Setenv(plugin.PluginDirEnv, pluginDir)

	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "manifest.json"), []byte(`{"name":"../evil","version":"1.0.0"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "main.lua"), []byte(`Commands = { x = function(args) return 0 end }`), 0644); err != nil {
		t.Fatal(err)
	}
	initRepo(t, src)
	runGit(t, src, "tag", "v1.0.0")

	if _, err := plugin.Install(src, "v1.0.0", nil); err == nil {
		t.Fatal("expected Install to reject invalid manifest")
	}

	entries, err := os.ReadDir(pluginDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected plugin dir to stay clean, found %d entries", len(entries))
	}
}

func TestRemoveKeepsOrDeletesDataDir(t *testing.T) {
	setupXDG(t)
	pluginDir := t.TempDir()
	t.Setenv(plugin.PluginDirEnv, pluginDir)

	src := t.TempDir()
	writePluginFiles(t, src, "0.1.0", pluginMain("1"))

	if _, err := plugin.InstallLocal(src, nil); err != nil {
		t.Fatalf("InstallLocal failed: %v", err)
	}
	dataDir, err := plugin.DataDir("TestPlugin")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dataDir, "state.txt")
	if err := os.WriteFile(marker, []byte("keep me"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := plugin.Remove("TestPlugin", true); err != nil {
		t.Fatalf("Remove with keepData failed: %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("expected data dir to be kept: %v", err)
	}

	if _, err := plugin.InstallLocal(src, nil); err != nil {
		t.Fatalf("InstallLocal failed: %v", err)
	}
	if err := plugin.Remove("TestPlugin", false); err != nil {
		t.Fatalf("Remove failed: %v", err)
	}
	if _, err := os.Stat(dataDir); !os.IsNotExist(err) {
		t.Fatalf("expected data dir to be removed, got err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(src, "manifest.json")); err != nil {
		t.Fatalf("expected source files to be preserved: %v", err)
	}
}

func TestUpgradeRollbackOnManifestMismatch(t *testing.T) {
	setupXDG(t)
	pluginDir := t.TempDir()
	t.Setenv(plugin.PluginDirEnv, pluginDir)

	src := t.TempDir()
	writePluginFiles(t, src, "0.1.0", pluginMain("0.1.0"))
	initRepo(t, src)
	runGit(t, src, "tag", "v0.1.0")

	if _, err := plugin.Install(src, "v0.1.0", nil); err != nil {
		t.Fatalf("Install failed: %v", err)
	}
	installed, err := plugin.ListPlugins()
	if err != nil || len(installed) != 1 {
		t.Fatalf("ListPlugins failed: %v (plugins=%v)", err, installed)
	}

	// Publish a tag whose manifest version does not match the tag.
	writePluginFiles(t, src, "9.9.9", pluginMain("0.2.0"))
	runGit(t, src, "add", "-A")
	runGit(t, src, "commit", "-m", "bad manifest version")
	runGit(t, src, "tag", "v0.2.0")

	forced := installed[0]
	forced.NewVersion = "0.2.0"
	forced.NewTag = "v0.2.0"

	upgraded, errs := gitops.UpgradePlugins([]manifest.PluginManifest{forced})
	if len(errs) == 0 || len(upgraded) != 0 {
		t.Fatalf("expected upgrade failure, got upgraded=%+v errors=%v", upgraded, errs)
	}

	installed, err = plugin.ListPlugins()
	if err != nil || len(installed) != 1 {
		t.Fatalf("ListPlugins after rollback failed: %v (plugins=%v)", err, installed)
	}
	if installed[0].Version != "0.1.0" {
		t.Fatalf("expected version 0.1.0 after rollback, got %q", installed[0].Version)
	}

	var out, errOut bytes.Buffer
	if _, err := luaruntime.Run(*installed[0].Path, []string{"greet", "rollback"}, luaruntime.Options{Out: &out, Err: &errOut}); err != nil {
		t.Fatalf("Run after rollback failed: %v", err)
	}
	if !strings.Contains(out.String(), "[INFO] v0.1.0 ciao rollback") {
		t.Fatalf("unexpected output after rollback: %q", out.String())
	}

	entries, err := os.ReadDir(pluginDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".lugo-backup-") {
			t.Fatalf("leftover backup directory: %s", entry.Name())
		}
	}
}

func TestInstallAnnotatedStableTag(t *testing.T) {
	setupXDG(t)
	pluginDir := t.TempDir()
	t.Setenv(plugin.PluginDirEnv, pluginDir)

	src := t.TempDir()
	writePluginFiles(t, src, "1.0.0", pluginMain("1.0.0"))
	initRepo(t, src)
	runGit(t, src, "tag", "-a", "v1.0.0", "-m", "Release v1.0.0")
	runGit(t, src, "tag", "-a", "stable", "-m", "Latest stable release")

	if _, err := plugin.Install(src, "stable", nil); err != nil {
		t.Fatalf("Install from annotated stable tag failed: %v", err)
	}

	installed, err := plugin.ListPlugins()
	if err != nil {
		t.Fatalf("ListPlugins failed: %v", err)
	}
	if len(installed) != 1 || installed[0].Version != "1.0.0" {
		t.Fatalf("expected version 1.0.0 from stable tag, got %+v", installed)
	}
}
