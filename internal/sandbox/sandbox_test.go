package sandbox

import (
	"strings"
	"testing"

	"github.com/The-EpaG/LuGo/internal/manifest"
)

func TestArgsIsolationAndMounts(t *testing.T) {
	spec := Spec{
		PluginPath: "/plugins/demo",
		DataDir:    "/host/data/demo",
		Folders: []manifest.FolderPermission{
			{Path: "/host/ro", Mode: manifest.FolderModeRead},
			{Path: "/host/rw", Mode: manifest.FolderModeReadWrite},
		},
		Network:             false,
		PreApprovedCommands: []string{"echo", "ffmpeg"},
		IPCSocketPath:       "/tmp/lugo-ipc-123/sock",
		Debug:               true,
		Args:                []string{"arg1", "arg2"},
	}

	args, err := Args(spec, "/usr/local/bin/lugo")
	if err != nil {
		t.Fatalf("Args failed: %v", err)
	}
	joined := strings.Join(args, " ")

	for _, want := range []string{
		"--unshare-all",
		"--die-with-parent",
		"--new-session",
		"--clearenv",
		"--ro-bind /usr/local/bin/lugo /lugo",
		"--ro-bind /plugins/demo /plugins/demo",
		"--bind /host/data/demo /data",
		"--ro-bind /host/ro /host/ro",
		"--bind /host/rw /host/rw",
		"--bind /tmp/lugo-ipc-123 /tmp/lugo-ipc-123",
		"--tmpfs /tmp",
		"--proc /proc",
		"--dev /dev",
		"--setenv PATH " + SandboxPathValue,
		"--setenv HOME /data",
		"--setenv LUGO_DATA /data",
		"--setenv TMPDIR /tmp",
		"--setenv LUGO_IPC_SOCK /tmp/lugo-ipc-123/sock",
		"--setenv LUGO_PREAPPROVED_COMMANDS echo,ffmpeg",
		"--setenv LUGO_CHILD_DEBUG 1",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("sandbox args missing %q:\n%s", want, joined)
		}
	}

	if strings.Contains(joined, "--share-net") {
		t.Fatalf("sandbox should not share network by default:\n%s", joined)
	}

	tail := strings.Join(args[len(args)-5:], " ")
	if tail != "/lugo __exec /plugins/demo arg1 arg2" {
		t.Fatalf("unexpected command tail: %q", tail)
	}
}

func TestArgsWithNetworkAndNoIPC(t *testing.T) {
	spec := Spec{
		PluginPath: "/plugins/demo",
		DataDir:    "/host/data/demo",
		Network:    true,
	}
	args, err := Args(spec, "/usr/local/bin/lugo")
	if err != nil {
		t.Fatalf("Args failed: %v", err)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--share-net") {
		t.Fatalf("expected --share-net when network granted:\n%s", joined)
	}
	if strings.Contains(joined, IPCSocketEnv) {
		t.Fatalf("unexpected IPC socket env without socket:\n%s", joined)
	}
	if strings.Contains(joined, PreApprovedEnv) {
		t.Fatalf("unexpected pre-approved env without commands:\n%s", joined)
	}
}

func TestArgsRejectsRelativePaths(t *testing.T) {
	_, err := Args(Spec{PluginPath: "relative/plugin", DataDir: "/abs/data"}, "/abs/lugo")
	if err == nil {
		t.Fatal("expected relative plugin path to be rejected")
	}
	_, err = Args(Spec{PluginPath: "/abs/plugin", DataDir: "relative/data"}, "/abs/lugo")
	if err == nil {
		t.Fatal("expected relative data dir to be rejected")
	}
}

func TestTmpfsMountedBeforeTmpBinds(t *testing.T) {
	args, err := Args(Spec{PluginPath: "/tmp/plugin", DataDir: "/tmp/data"}, "/usr/local/bin/lugo")
	if err != nil {
		t.Fatalf("Args failed: %v", err)
	}

	tmpfsIdx := -1
	bindIdx := -1
	for i := 0; i < len(args)-1; i++ {
		if args[i] == "--tmpfs" && args[i+1] == "/tmp" && tmpfsIdx == -1 {
			tmpfsIdx = i
		}
		if args[i] == "--ro-bind" && args[i+1] == "/tmp/plugin" && bindIdx == -1 {
			bindIdx = i
		}
	}
	if tmpfsIdx == -1 || bindIdx == -1 {
		t.Fatalf("missing tmpfs or plugin bind in args: %v", args)
	}
	if tmpfsIdx > bindIdx {
		t.Fatalf("--tmpfs /tmp must precede binds under /tmp: %v", args)
	}
}
