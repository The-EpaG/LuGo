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
function Create(args)
	LugoLog(LogLevels.INFO, "hello " .. args[1])
	LugoLog(LogLevels.DEBUG, "debug " .. args[2])
	LugoLog(LogLevels.ERROR, "oops")
	return 3
end
`)

	var out, errOut bytes.Buffer
	code, err := Run(dir, []string{"world", "detail"}, Options{Debug: true, Out: &out, Err: &errOut})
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
function Create(args)
	LugoLog(LogLevels.INFO, "visible")
	LugoLog(LogLevels.DEBUG, "hidden")
	return 0
end
`)

	var out, errOut bytes.Buffer
	if _, err := Run(dir, nil, Options{Out: &out, Err: &errOut}); err != nil {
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
	dir := writePlugin(t, `function Create(args) end`)

	code, err := Run(dir, nil, Options{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}})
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
		{"missing Create", `local x = 1`, "does not define Create"},
		{"Create not function", `Create = 5`, "is not a function"},
		{"non numeric return", `function Create(args) return "ok" end`, "must return a number or nil"},
		{"lua runtime error", `function Create(args) error("boom") end`, "boom"},
		{"syntax error", `function Create(args)`, "failed to load"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := writePlugin(t, tt.mainLua)
			_, err := Run(dir, nil, Options{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected error containing %q, got %v", tt.want, err)
			}
		})
	}
}

func TestRunMissingMainFile(t *testing.T) {
	_, err := Run(t.TempDir(), nil, Options{Out: &bytes.Buffer{}, Err: &bytes.Buffer{}})
	if err == nil || !strings.Contains(err.Error(), "failed to load") {
		t.Fatalf("expected load error, got %v", err)
	}
}
