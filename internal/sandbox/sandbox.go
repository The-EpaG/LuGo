package sandbox

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/The-EpaG/Lugo/internal/manifest"
)

const (
	ChildCommand     = "__exec"
	BinaryPath       = "/lugo"
	DataDirPath      = "/data"
	IPCSocketEnv     = "LUGO_IPC_SOCK"
	PreApprovedEnv   = "LUGO_PREAPPROVED_COMMANDS"
	ManifestInfoEnv  = "LUGO_MANIFEST_INFO"
	DebugEnv         = "LUGO_CHILD_DEBUG"
	SandboxPathValue = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
)

type Spec struct {
	PluginPath          string
	DataDir             string
	Folders             []manifest.FolderPermission
	Network             bool
	PreApprovedCommands []string
	IPCSocketPath       string
	ManifestInfo        string
	Debug               bool
	Args                []string
}

// Args builds the bwrap argument list for running a plugin inside the sandbox.
func Args(spec Spec, lugoBinary string) ([]string, error) {
	pluginPath := filepath.Clean(spec.PluginPath)
	dataDir := filepath.Clean(spec.DataDir)
	if !filepath.IsAbs(pluginPath) {
		return nil, fmt.Errorf("plugin path %q must be absolute", spec.PluginPath)
	}
	if !filepath.IsAbs(dataDir) {
		return nil, fmt.Errorf("data directory %q must be absolute", spec.DataDir)
	}
	if !filepath.IsAbs(lugoBinary) {
		return nil, fmt.Errorf("lugo binary path %q must be absolute", lugoBinary)
	}

	args := []string{
		"--unshare-all",
		"--die-with-parent",
		"--new-session",
		"--clearenv",
	}
	if spec.Network {
		args = append(args, "--share-net")
	}

	// Mount the private /tmp before any bind whose destination may live under /tmp.
	args = append(args, "--tmpfs", "/tmp")

	args = append(args, "--ro-bind", lugoBinary, BinaryPath)

	for _, path := range []string{
		"/usr", "/bin", "/lib", "/lib64", "/sbin",
		"/etc/ld.so.cache",
		"/etc/resolv.conf", "/etc/hosts", "/etc/nsswitch.conf",
		"/etc/host.conf", "/etc/protocols", "/etc/services",
		"/etc/ssl", "/etc/ca-certificates", "/etc/pki",
	} {
		if _, err := os.Lstat(path); err == nil {
			args = append(args, "--ro-bind", path, path)
		}
	}

	args = append(args,
		"--ro-bind", pluginPath, pluginPath,
		"--bind", dataDir, DataDirPath,
	)

	for _, folder := range spec.Folders {
		path := filepath.Clean(folder.Path)
		if !filepath.IsAbs(path) {
			return nil, fmt.Errorf("folder permission %q must be absolute", folder.Path)
		}
		bindFlag := "--ro-bind"
		switch folder.Mode {
		case manifest.FolderModeRead:
		case manifest.FolderModeReadWrite:
			bindFlag = "--bind"
		default:
			return nil, fmt.Errorf("invalid mode %q for folder %q", folder.Mode, folder.Path)
		}
		args = append(args, bindFlag, path, path)
	}

	if spec.IPCSocketPath != "" {
		socketDir := filepath.Dir(spec.IPCSocketPath)
		args = append(args, "--bind", socketDir, socketDir)
	}

	args = append(args,
		"--proc", "/proc",
		"--dev", "/dev",
	)

	args = append(args,
		"--setenv", "PATH", SandboxPathValue,
		"--setenv", "HOME", DataDirPath,
		"--setenv", "LUGO_DATA", DataDirPath,
		"--setenv", "TMPDIR", "/tmp",
	)

	if spec.IPCSocketPath != "" {
		args = append(args, "--setenv", IPCSocketEnv, spec.IPCSocketPath)
	}
	if len(spec.PreApprovedCommands) > 0 {
		args = append(args, "--setenv", PreApprovedEnv, strings.Join(spec.PreApprovedCommands, ","))
	}
	if spec.ManifestInfo != "" {
		args = append(args, "--setenv", ManifestInfoEnv, spec.ManifestInfo)
	}
	if spec.Debug {
		args = append(args, "--setenv", DebugEnv, "1")
	}

	args = append(args, BinaryPath, ChildCommand, pluginPath)
	args = append(args, spec.Args...)

	return args, nil
}
