package runtime

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePlugin(t *testing.T, mainLua string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte(mainLua), 0644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRunArgsLogsAndExitCode(t *testing.T) {
	dir := writePlugin(t, `
Commands = {
	main = function(args)
		LugoLog(LogLevels.INFO, "hello " .. args[1])
		LugoLog(LogLevels.DEBUG, "debug " .. args[2])
		LugoLog(LogLevels.ERROR, "oops")
		return 3
	end,
}
`)

	var out, errOut bytes.Buffer
	code, err := Run(dir, []string{"main", "world", "detail"}, Options{Debug: true, Out: &out, Err: &errOut})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if code != 3 {
		t.Fatalf("expected exit code 3, got %d", code)
	}
	if !strings.Contains(out.String(), "[INFO] hello world\n") {
		t.Fatalf("missing INFO output, got %q", out.String())
	}
	if !strings.Contains(out.String(), "[DEBUG] debug detail\n") {
		t.Fatalf("missing DEBUG output with Debug=true, got %q", out.String())
	}
	if !strings.Contains(errOut.String(), "[ERROR] oops\n") {
		t.Fatalf("missing ERROR output on err writer, got %q", errOut.String())
	}
}

func TestRunHidesDebugByDefault(t *testing.T) {
	dir := writePlugin(t, `
Commands = {
	main = function(args)
		LugoLog(LogLevels.INFO, "visible")
		LugoLog(LogLevels.DEBUG, "hidden")
		return 0
	end,
}
`)

	var out, errOut bytes.Buffer
	if _, err := Run(dir, []string{"main"}, Options{Out: &out, Err: &errOut}); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.Contains(out.String(), "visible") {
		t.Fatalf("missing INFO output, got %q", out.String())
	}
	if strings.Contains(out.String(), "hidden") {
		t.Fatalf("DEBUG output should be hidden, got %q", out.String())
	}
}

func TestRunNilReturnIsZero(t *testing.T) {
	dir := writePlugin(t, `Commands = { main = function(args) end }`)

	code, err := Run(dir, []string{"main"}, Options{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
}

func TestRunErrors(t *testing.T) {
	tests := []struct {
		name    string
		mainLua string
		want    string
	}{
		{"missing Commands", `local x = 1`, "does not define Commands"},
		{"Commands not table", `Commands = 5`, "does not define Commands"},
		{"non numeric return", `Commands = { main = function(args) return "ok" end }`, "must return a number or nil"},
		{"lua runtime error", `Commands = { main = function(args) error("boom") end }`, "boom"},
		{"syntax error", `Commands = {`, "failed to load"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writePlugin(t, tt.mainLua)
			_, err := Run(dir, []string{"main"}, Options{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected error containing %q, got %v", tt.want, err)
			}
		})
	}
}

func TestRunMissingMainFile(t *testing.T) {
	_, err := Run(t.TempDir(), []string{"main"}, Options{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}})
	if err == nil || !strings.Contains(err.Error(), "failed to load") {
		t.Fatalf("expected load error, got %v", err)
	}
}

func TestSafeLibsRestricted(t *testing.T) {
	dir := writePlugin(t, `
Commands = {
	main = function(args)
		assert(os.execute == nil, "os.execute should be removed")
		assert(io.popen == nil, "io.popen should be removed")
		assert(debug == nil, "debug library should not be loaded")
		return 0
	end,
}
`)

	if _, err := Run(dir, []string{"main"}, Options{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}}); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
}

func TestLugoExecPreApproved(t *testing.T) {
	dir := writePlugin(t, `
Commands = {
	main = function(args)
		local code, out, errout = LugoExec("echo", {"hello", "exec"})
		LugoLog(LogLevels.INFO, "code=" .. code .. " out=" .. out)
		return 0
	end,
}
`)

	var out, errOut bytes.Buffer
	if _, err := Run(dir, []string{"main"}, Options{Out: &out, Err: &errOut, ApprovedCommands: []string{"echo"}}); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.Contains(out.String(), "[INFO] code=0 out=hello exec") {
		t.Fatalf("unexpected output: %q", out.String())
	}
}

func TestLugoExecExitCode(t *testing.T) {
	dir := writePlugin(t, `
Commands = {
	main = function(args)
		local code = LugoExec("sh", {"-c", "exit 7"})
		LugoLog(LogLevels.INFO, "code=" .. code)
		return 0
	end,
}
`)

	var out bytes.Buffer
	if _, err := Run(dir, []string{"main"}, Options{Out: &out, Err: &bytes.Buffer{}, ApprovedCommands: []string{"sh"}}); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !strings.Contains(out.String(), "[INFO] code=7") {
		t.Fatalf("unexpected output: %q", out.String())
	}
}

func TestLugoExecRequiresApproval(t *testing.T) {
	dir := writePlugin(t, `Commands = { main = function(args) LugoExec("echo", {}) return 0 end }`)

	_, err := Run(dir, []string{"main"}, Options{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}})
	if err == nil || !strings.Contains(err.Error(), "not approved") {
		t.Fatalf("expected not approved error, got %v", err)
	}
}

func TestLugoExecApprovalCallback(t *testing.T) {
	dir := writePlugin(t, `
Commands = {
	main = function(args)
		local code, out = LugoExec("echo", {"once"})
		LugoLog(LogLevels.INFO, "code=" .. code .. " out=" .. out)
		return 0
	end,
}
`)

	var calls []string
	var out bytes.Buffer
	_, err := Run(dir, []string{"main"}, Options{
		Out: &out,
		Err: &bytes.Buffer{},
		RequestApproval: func(cmd string, args []string) (bool, bool, error) {
			calls = append(calls, cmd+" "+strings.Join(args, " "))
			return true, false, nil
		},
	})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if len(calls) != 1 || calls[0] != "echo once" {
		t.Fatalf("unexpected approval calls: %v", calls)
	}
	if !strings.Contains(out.String(), "[INFO] code=0 out=once") {
		t.Fatalf("unexpected output: %q", out.String())
	}

	calls = nil
	_, err = Run(dir, []string{"main"}, Options{
		Out: &bytes.Buffer{},
		Err: &bytes.Buffer{},
		RequestApproval: func(cmd string, args []string) (bool, bool, error) {
			calls = append(calls, cmd)
			return false, false, nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "was not approved") {
		t.Fatalf("expected denied error, got %v", err)
	}
	if len(calls) != 1 {
		t.Fatalf("expected one approval call, got %v", calls)
	}
}

func TestLugoExecAlwaysCachesInRun(t *testing.T) {
	dir := writePlugin(t, `
Commands = {
	main = function(args)
		LugoExec("echo", {"a"})
		LugoExec("echo", {"b"})
		return 0
	end,
}
`)

	count := 0
	alwaysFn := func(string, []string) (bool, bool, error) {
		count++
		return true, true, nil
	}
	if _, err := Run(dir, []string{"main"}, Options{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, RequestApproval: alwaysFn}); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected always approval to be cached, calls=%d", count)
	}

	count = 0
	onceFn := func(string, []string) (bool, bool, error) {
		count++
		return true, false, nil
	}
	if _, err := Run(dir, []string{"main"}, Options{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, RequestApproval: onceFn}); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if count != 2 {
		t.Fatalf("expected yes-once to prompt twice, calls=%d", count)
	}
}

func TestLugoExecInvalidCommand(t *testing.T) {
	dir := writePlugin(t, `Commands = { main = function(args) LugoExec("../echo", {}) return 0 end }`)

	_, err := Run(dir, []string{"main"}, Options{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}})
	if err == nil || !strings.Contains(err.Error(), "invalid command name") {
		t.Fatalf("expected invalid command error, got %v", err)
	}
}

func TestLugoManifestReturnsCopy(t *testing.T) {
	dir := writePlugin(t, `
Commands = {
	main = function(args)
		local info = LugoManifest()
		LugoLog(LogLevels.INFO, info.name .. " " .. info.version .. " by " .. info.author)
		LugoLog(LogLevels.INFO, "folder=" .. info.folders[1].path .. " (" .. info.folders[1].mode .. ")")
		info.version = "hacked"
		local again = LugoManifest()
		LugoLog(LogLevels.INFO, "version_after=" .. again.version)
		return 0
	end,
}
`)
	manifestJSON := `{"name":"ManifestDemo","version":"1.2.3","command":"md","description":"desc","author":"Alice","permissions":{"folders":[{"path":"/tmp/demo","mode":"read"}]}}`
	manifestPath := filepath.Join(dir, "manifest.json")
	if err := os.WriteFile(manifestPath, []byte(manifestJSON), 0644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if _, err := Run(dir, []string{"main"}, Options{Out: &out, Err: &bytes.Buffer{}}); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"[INFO] ManifestDemo 1.2.3 by Alice",
		"[INFO] folder=/tmp/demo (read)",
		"[INFO] version_after=1.2.3",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("output missing %q:\n%s", want, text)
		}
	}

	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != manifestJSON {
		t.Fatalf("manifest.json was modified: %q", string(data))
	}
}

func TestRunCommandsDispatch(t *testing.T) {
	dir := writePlugin(t, `
Commands = {
	greet = function(args)
		LugoLog(LogLevels.INFO, "hello " .. args[1] .. " from " .. LugoManifest().command)
		return 4
	end,
	silent = function(args)
	end,
}
`)
	var out, errOut bytes.Buffer
	code, err := Run(dir, []string{"greet", "world"}, Options{
		Out:      &out,
		Err:      &errOut,
		Manifest: &ManifestInfo{Command: "demo"},
	})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if code != 4 {
		t.Fatalf("expected exit code 4, got %d", code)
	}
	if !strings.Contains(out.String(), "[INFO] hello world from demo") {
		t.Fatalf("unexpected output: %q", out.String())
	}

	code, err = Run(dir, []string{"silent"}, Options{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}})
	if err != nil || code != 0 {
		t.Fatalf("expected silent command to return 0, got code=%d err=%v", code, err)
	}
}

func TestRunCommandsErrors(t *testing.T) {
	dir := writePlugin(t, `
Commands = {
	ok = function(args) return 0 end,
	bad_return = function(args) return "nope" end,
	boom = function(args) error("kaboom") end,
	not_a_function = 42,
}
`)
	opts := Options{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}, Manifest: &ManifestInfo{Command: "demo"}}

	if _, err := Run(dir, nil, opts); err == nil || !strings.Contains(err.Error(), "missing command") || !strings.Contains(err.Error(), "lugo demo help") {
		t.Fatalf("expected missing command error with help hint, got %v", err)
	}
	if _, err := Run(dir, []string{"nope"}, opts); err == nil || !strings.Contains(err.Error(), `unknown command "nope"`) || !strings.Contains(err.Error(), "lugo demo help") {
		t.Fatalf("expected unknown command error with help hint, got %v", err)
	}
	if _, err := Run(dir, []string{"not_a_function"}, opts); err == nil || !strings.Contains(err.Error(), `unknown command "not_a_function"`) {
		t.Fatalf("expected non-function entry to be rejected, got %v", err)
	}
	if _, err := Run(dir, []string{"bad_return"}, opts); err == nil || !strings.Contains(err.Error(), "must return a number or nil") {
		t.Fatalf("expected bad return error, got %v", err)
	}
	if _, err := Run(dir, []string{"boom"}, opts); err == nil || !strings.Contains(err.Error(), "kaboom") {
		t.Fatalf("expected lua error, got %v", err)
	}
}
