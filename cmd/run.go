package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/The-EpaG/LuGo/internal/approvals"
	"github.com/The-EpaG/LuGo/internal/manifest"
	"github.com/The-EpaG/LuGo/internal/plugin"
	luaruntime "github.com/The-EpaG/LuGo/internal/runtime"
	"github.com/The-EpaG/LuGo/internal/sandbox"
	"github.com/The-EpaG/LuGo/internal/ui"
)

var (
	flagDebug     bool
	flagNet       bool
	flagNoSandbox bool
	flagRead      []string
	flagWrite     []string
)

func init() {
	rootCmd.PersistentFlags().BoolVar(&flagDebug, "debug", false, "Show DEBUG logs from plugins")
	rootCmd.PersistentFlags().StringArrayVar(&flagRead, "read", nil, "Grant read-only access to a host folder (repeatable)")
	rootCmd.PersistentFlags().StringArrayVar(&flagWrite, "write", nil, "Grant read-write access to a host folder (repeatable)")
	rootCmd.PersistentFlags().BoolVar(&flagNet, "net", false, "Grant network access to the plugin")
	rootCmd.PersistentFlags().BoolVar(&flagNoSandbox, "no-sandbox", false, "Run the plugin without bubblewrap (not recommended)")
}

type ipcRequest struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

type ipcResponse struct {
	Allow  bool `json:"allow"`
	Always bool `json:"always"`
}

func resolvePluginSourcePath(m *manifest.PluginManifest) (string, error) {
	path := *m.Path
	if m.Local {
		target, err := filepath.EvalSymlinks(path)
		if err != nil {
			return "", fmt.Errorf("could not resolve local plugin path %q: %w", path, err)
		}
		path = target
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("could not resolve plugin path %q: %w", path, err)
	}
	return abs, nil
}

func buildFolderMounts(base *manifest.Permissions, readDirs, writeDirs []string) ([]manifest.FolderPermission, error) {
	modes := map[string]string{}
	if base != nil {
		for _, f := range base.Folders {
			path := filepath.Clean(f.Path)
			info, err := os.Stat(path)
			if err != nil || !info.IsDir() {
				ui.Warnf("Skipping unavailable folder %q declared in manifest", path)
				continue
			}
			modes[path] = f.Mode
		}
	}

	add := func(dirs []string, mode string) error {
		for _, dir := range dirs {
			if dir == "" {
				return fmt.Errorf("empty folder path")
			}
			abs, err := filepath.Abs(dir)
			if err != nil {
				return fmt.Errorf("could not resolve folder %q: %w", dir, err)
			}
			abs = filepath.Clean(abs)
			if abs == "/" {
				return fmt.Errorf("cannot grant access to the filesystem root")
			}
			info, err := os.Stat(abs)
			if err != nil {
				return fmt.Errorf("granted folder %q: %w", dir, err)
			}
			if !info.IsDir() {
				return fmt.Errorf("granted folder %q is not a directory", dir)
			}
			if mode == manifest.FolderModeReadWrite {
				modes[abs] = mode
			} else if existing, ok := modes[abs]; !ok || existing != manifest.FolderModeReadWrite {
				modes[abs] = mode
			}
		}
		return nil
	}

	if err := add(readDirs, manifest.FolderModeRead); err != nil {
		return nil, err
	}
	if err := add(writeDirs, manifest.FolderModeReadWrite); err != nil {
		return nil, err
	}

	var result []manifest.FolderPermission
	for path, mode := range modes {
		result = append(result, manifest.FolderPermission{Path: path, Mode: mode})
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Path < result[j].Path
	})

	return result, nil
}

func approvedCommandsFor(rec approvals.Record) []string {
	set := map[string]bool{}
	if rec.Permissions != nil {
		for _, c := range rec.Permissions.Commands {
			set[c] = true
		}
	}
	for _, c := range rec.AlwaysCommands {
		set[c] = true
	}
	var list []string
	for c := range set {
		list = append(list, c)
	}
	sort.Strings(list)
	return list
}

func startApprovalServer(socketPath, pluginName string, a *asker) (net.Listener, *sync.WaitGroup, error) {
	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		return nil, nil, err
	}
	if err := os.Chmod(socketPath, 0600); err != nil {
		ln.Close()
		return nil, nil, err
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			handleApprovalConn(conn, pluginName, a)
		}
	}()

	return ln, &wg, nil
}

func handleApprovalConn(conn net.Conn, pluginName string, a *asker) {
	defer conn.Close()
	dec := json.NewDecoder(conn)
	enc := json.NewEncoder(conn)

	for {
		var req ipcRequest
		if err := dec.Decode(&req); err != nil {
			return
		}

		resp := ipcResponse{}
		question := fmt.Sprintf("Plugin %q wants to run: %s", pluginName, req.Command)
		if len(req.Args) > 0 {
			question += " " + strings.Join(req.Args, " ")
		}
		question += ". Allow?"

		choice, err := a.commandChoice(question)
		switch {
		case err != nil:
			fmt.Fprintf(os.Stderr, "Warning: %v\n", err)
		case choice == "yes":
			resp.Allow = true
		case choice == "always":
			resp.Allow = true
			resp.Always = true
			if err := approvals.AddAlwaysCommand(pluginName, req.Command); err != nil {
				fmt.Fprintf(os.Stderr, "Warning: could not remember command %q: %v\n", req.Command, err)
			}
		}

		if err := enc.Encode(resp); err != nil {
			return
		}
	}
}

func requestCommandApproval(socketPath, command string, args []string) (bool, bool, error) {
	conn, err := net.Dial("unix", socketPath)
	if err != nil {
		return false, false, fmt.Errorf("could not contact lugo approval server: %w", err)
	}
	defer conn.Close()

	if err := json.NewEncoder(conn).Encode(ipcRequest{Command: command, Args: args}); err != nil {
		return false, false, err
	}
	var resp ipcResponse
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		return false, false, err
	}
	return resp.Allow, resp.Always, nil
}

func runPluginCommand(name string, args []string, opts runOptions) (int, error) {
	plugins, err := plugin.ListPlugins()
	if err != nil {
		return 0, fmt.Errorf("could not list installed plugins: %w", err)
	}

	var found *manifest.PluginManifest
	for i := range plugins {
		if plugins[i].Command() == name && plugins[i].Path != nil {
			found = &plugins[i]
			break
		}
	}
	if found == nil {
		return 0, fmt.Errorf("unknown command %q: no installed plugin provides it (run 'lugo list' to see installed plugins)", name)
	}

	a := newAsker()
	rec, err := ensurePermissionsApproved(a, found)
	if err != nil {
		return 0, err
	}

	sourcePath, err := resolvePluginSourcePath(found)
	if err != nil {
		return 0, err
	}

	dataDir, err := plugin.DataDir(found.Name)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return 0, fmt.Errorf("could not create plugin data directory %q: %w", dataDir, err)
	}

	mounts, err := buildFolderMounts(rec.Permissions, opts.Read, opts.Write)
	if err != nil {
		return 0, err
	}

	network := opts.Net || (rec.Permissions != nil && rec.Permissions.Network)
	preApproved := approvedCommandsFor(rec)

	manifestInfoJSON, err := json.Marshal(luaruntime.ManifestInfoFromManifest(found))
	if err != nil {
		return 0, fmt.Errorf("could not encode manifest info: %w", err)
	}
	manifestInfo := string(manifestInfoJSON)

	ipcDir, err := os.MkdirTemp("", "lugo-ipc-*")
	if err != nil {
		return 0, fmt.Errorf("could not create IPC directory: %w", err)
	}
	defer os.RemoveAll(ipcDir)
	socketPath := filepath.Join(ipcDir, "sock")

	ln, wg, err := startApprovalServer(socketPath, found.Name, a)
	if err != nil {
		return 0, fmt.Errorf("could not start approval server: %w", err)
	}
	defer func() {
		ln.Close()
		wg.Wait()
	}()

	lugoExe, err := os.Executable()
	if err != nil {
		return 0, fmt.Errorf("could not determine lugo executable path: %w", err)
	}

	var cmd *exec.Cmd
	if opts.NoSandbox {
		ui.Warnf("Running plugin %q without bubblewrap sandbox (--no-sandbox).", found.Name)
		cmd = exec.Command(lugoExe, append([]string{sandbox.ChildCommand, sourcePath}, args...)...)
		childEnv := []string{
			"PATH=" + sandbox.SandboxPathValue,
			"HOME=" + dataDir,
			"LUGO_DATA=" + dataDir,
			"TMPDIR=/tmp",
			sandbox.IPCSocketEnv + "=" + socketPath,
			sandbox.ManifestInfoEnv + "=" + manifestInfo,
		}
		if len(preApproved) > 0 {
			childEnv = append(childEnv, sandbox.PreApprovedEnv+"="+strings.Join(preApproved, ","))
		}
		if opts.Debug {
			childEnv = append(childEnv, sandbox.DebugEnv+"=1")
		}
		cmd.Env = childEnv
	} else {
		bwrapPath, err := exec.LookPath("bwrap")
		if err != nil {
			return 0, fmt.Errorf("bubblewrap (bwrap) not found: install bubblewrap to run plugins, or use --no-sandbox (not recommended)")
		}
		bwrapArgs, err := sandbox.Args(sandbox.Spec{
			PluginPath:          sourcePath,
			DataDir:             dataDir,
			Folders:             mounts,
			Network:             network,
			PreApprovedCommands: preApproved,
			IPCSocketPath:       socketPath,
			ManifestInfo:        manifestInfo,
			Debug:               opts.Debug,
			Args:                args,
		}, lugoExe)
		if err != nil {
			return 0, err
		}
		cmd = exec.Command(bwrapPath, bwrapArgs...)
		cmd.Env = os.Environ()
	}

	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), nil
		}
		return 0, fmt.Errorf("failed to run plugin %q: %w", found.Name, err)
	}

	return 0, nil
}

func runExecChild(args []string) (int, error) {
	if len(args) < 1 {
		return 0, fmt.Errorf("%s requires a plugin path", sandbox.ChildCommand)
	}
	pluginPath := args[0]
	pluginArgs := args[1:]

	debug := os.Getenv(sandbox.DebugEnv) == "1"
	preApprovedRaw := os.Getenv(sandbox.PreApprovedEnv)
	socketPath := os.Getenv(sandbox.IPCSocketEnv)
	manifestInfoRaw := os.Getenv(sandbox.ManifestInfoEnv)
	_ = os.Unsetenv(sandbox.PreApprovedEnv)
	_ = os.Unsetenv(sandbox.IPCSocketEnv)
	_ = os.Unsetenv(sandbox.ManifestInfoEnv)
	_ = os.Unsetenv(sandbox.DebugEnv)

	var approved []string
	if preApprovedRaw != "" {
		for _, c := range strings.Split(preApprovedRaw, ",") {
			if c != "" {
				approved = append(approved, c)
			}
		}
	}

	var manifestInfo *luaruntime.ManifestInfo
	if manifestInfoRaw != "" {
		var info luaruntime.ManifestInfo
		if err := json.Unmarshal([]byte(manifestInfoRaw), &info); err != nil {
			return 0, fmt.Errorf("invalid manifest info: %w", err)
		}
		manifestInfo = &info
	}

	opts := luaruntime.Options{
		Debug:            debug,
		Out:              os.Stdout,
		Err:              os.Stderr,
		Manifest:         manifestInfo,
		ApprovedCommands: approved,
	}
	if socketPath != "" {
		opts.RequestApproval = func(command string, commandArgs []string) (bool, bool, error) {
			return requestCommandApproval(socketPath, command, commandArgs)
		}
	}

	return luaruntime.Run(pluginPath, pluginArgs, opts)
}
