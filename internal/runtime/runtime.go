package runtime

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"

	"github.com/The-EpaG/Lugo/internal/manifest"
	lua "github.com/yuin/gopher-lua"
)

const (
	LogLevelDebug = 1
	LogLevelInfo  = 2
	LogLevelError = 3
)

var commandNamePattern = regexp.MustCompile(`^[A-Za-z0-9._+-]+$`)

type FolderInfo struct {
	Path string `json:"path"`
	Mode string `json:"mode"`
}

type ManifestInfo struct {
	Name        string       `json:"name"`
	Version     string       `json:"version"`
	Command     string       `json:"command"`
	Description string       `json:"description,omitempty"`
	Author      string       `json:"author,omitempty"`
	Folders     []FolderInfo `json:"folders,omitempty"`
}

// ManifestInfoFromManifest builds the read-only metadata exposed to plugins
// through LugoManifest().
func ManifestInfoFromManifest(m *manifest.PluginManifest) *ManifestInfo {
	info := &ManifestInfo{
		Name:        m.Name,
		Version:     m.Version,
		Command:     m.Command(),
		Description: m.Description,
		Author:      m.Author,
	}
	if resolved, err := m.ResolvedPermissions(); err == nil {
		for _, folder := range resolved.Folders {
			info.Folders = append(info.Folders, FolderInfo{Path: folder.Path, Mode: folder.Mode})
		}
	}
	return info
}

type Options struct {
	Debug            bool
	Out              io.Writer
	Err              io.Writer
	Manifest         *ManifestInfo
	ApprovedCommands []string
	// RequestApproval is called for commands that are not pre-approved.
	// Returning allow=true, always=false allows only this invocation.
	RequestApproval func(command string, args []string) (allow bool, always bool, err error)
}

// Run loads <pluginPath>/main.lua and calls Create(args).
// The numeric return value of Create is used as exit code.
func Run(pluginPath string, args []string, opts Options) (int, error) {
	if opts.Out == nil {
		opts.Out = os.Stdout
	}
	if opts.Err == nil {
		opts.Err = os.Stderr
	}

	mainFile := filepath.Join(pluginPath, "main.lua")
	L := lua.NewState(lua.Options{SkipOpenLibs: true})
	defer L.Close()

	info := opts.Manifest
	if info == nil {
		if m, err := manifest.Read(pluginPath); err == nil {
			info = ManifestInfoFromManifest(m)
		}
	}

	openSafeLibs(L)
	registerHostAPI(L, opts, info)

	if err := L.DoFile(mainFile); err != nil {
		return 0, fmt.Errorf("failed to load %s: %w", mainFile, err)
	}

	commandsVal := L.GetGlobal("Commands")
	if commandsVal.Type() == lua.LTTable {
		return callCommand(L, commandsVal.(*lua.LTable), args, info)
	}

	// Legacy fallback for plugins written before the Commands table existed.
	createFn := L.GetGlobal("Create")
	if createFn == lua.LNil {
		return 0, fmt.Errorf("plugin %s does not define Commands", pluginPath)
	}
	if createFn.Type() != lua.LTFunction {
		return 0, fmt.Errorf("plugin %s: Create is not a function", pluginPath)
	}

	argTable := L.NewTable()
	for i, arg := range args {
		argTable.RawSetInt(i+1, lua.LString(arg))
	}

	if err := L.CallByParam(lua.P{Fn: createFn, NRet: 1, Protect: true}, argTable); err != nil {
		return 0, fmt.Errorf("plugin error: %w", err)
	}

	ret := L.Get(-1)
	L.Pop(1)
	return returnCode(ret)
}

func callCommand(L *lua.LState, commands *lua.LTable, args []string, info *ManifestInfo) (int, error) {
	pluginCommand := "plugin"
	if info != nil && info.Command != "" {
		pluginCommand = info.Command
	}

	if len(args) == 0 {
		return 0, fmt.Errorf("missing command; run 'lugo %s help' for available commands", pluginCommand)
	}

	commandName := args[0]
	fn := commands.RawGetString(commandName)
	if fn.Type() != lua.LTFunction {
		return 0, fmt.Errorf("unknown command %q; run 'lugo %s help' for available commands", commandName, pluginCommand)
	}

	argTable := L.NewTable()
	for i, arg := range args[1:] {
		argTable.RawSetInt(i+1, lua.LString(arg))
	}

	if err := L.CallByParam(lua.P{Fn: fn, NRet: 1, Protect: true}, argTable); err != nil {
		return 0, fmt.Errorf("plugin error: %w", err)
	}

	ret := L.Get(-1)
	L.Pop(1)
	return returnCode(ret)
}

func returnCode(ret lua.LValue) (int, error) {
	switch v := ret.(type) {
	case *lua.LNilType:
		return 0, nil
	case lua.LNumber:
		return int(v), nil
	default:
		return 0, fmt.Errorf("command must return a number or nil, got %s", ret.Type().String())
	}
}

func openSafeLibs(L *lua.LState) {
	libs := []struct {
		name string
		fn   lua.LGFunction
	}{
		{lua.LoadLibName, lua.OpenPackage},
		{lua.BaseLibName, lua.OpenBase},
		{lua.TabLibName, lua.OpenTable},
		{lua.StringLibName, lua.OpenString},
		{lua.MathLibName, lua.OpenMath},
		{lua.CoroutineLibName, lua.OpenCoroutine},
		{lua.IoLibName, lua.OpenIo},
		{lua.OsLibName, lua.OpenOs},
	}
	for _, lib := range libs {
		L.Push(L.NewFunction(lib.fn))
		L.Push(lua.LString(lib.name))
		L.Call(1, 0)
	}

	if osLib, ok := L.GetGlobal("os").(*lua.LTable); ok {
		osLib.RawSetString("execute", lua.LNil)
	}
	if ioLib, ok := L.GetGlobal("io").(*lua.LTable); ok {
		ioLib.RawSetString("popen", lua.LNil)
	}
}

func registerHostAPI(L *lua.LState, opts Options, info *ManifestInfo) {
	if info == nil {
		info = &ManifestInfo{}
	}

	L.SetGlobal("LugoManifest", L.NewFunction(func(L *lua.LState) int {
		t := L.NewTable()
		t.RawSetString("name", lua.LString(info.Name))
		t.RawSetString("version", lua.LString(info.Version))
		t.RawSetString("command", lua.LString(info.Command))
		t.RawSetString("description", lua.LString(info.Description))
		t.RawSetString("author", lua.LString(info.Author))

		folders := L.NewTable()
		for i, folder := range info.Folders {
			entry := L.NewTable()
			entry.RawSetString("path", lua.LString(folder.Path))
			entry.RawSetString("mode", lua.LString(folder.Mode))
			folders.RawSetInt(i+1, entry)
		}
		t.RawSetString("folders", folders)

		L.Push(t)
		return 1
	}))

	levels := L.NewTable()
	levels.RawSetString("DEBUG", lua.LNumber(LogLevelDebug))
	levels.RawSetString("INFO", lua.LNumber(LogLevelInfo))
	levels.RawSetString("ERROR", lua.LNumber(LogLevelError))
	L.SetGlobal("LogLevels", levels)

	L.SetGlobal("LugoLog", L.NewFunction(func(L *lua.LState) int {
		level := L.CheckInt(1)
		msg := L.CheckString(2)

		switch level {
		case LogLevelDebug:
			if opts.Debug {
				fmt.Fprintf(opts.Out, "[DEBUG] %s\n", msg)
			}
		case LogLevelInfo:
			fmt.Fprintf(opts.Out, "[INFO] %s\n", msg)
		case LogLevelError:
			fmt.Fprintf(opts.Err, "[ERROR] %s\n", msg)
		default:
			fmt.Fprintf(opts.Out, "[LOG %d] %s\n", level, msg)
		}

		return 0
	}))

	approved := map[string]bool{}
	for _, command := range opts.ApprovedCommands {
		approved[command] = true
	}

	L.SetGlobal("LugoExec", L.NewFunction(func(L *lua.LState) int {
		command := L.CheckString(1)
		if !commandNamePattern.MatchString(command) {
			L.RaiseError("invalid command name %q", command)
			return 0
		}

		var args []string
		if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
			argTable := L.CheckTable(2)
			for i := 1; i <= argTable.Len(); i++ {
				args = append(args, argTable.RawGetInt(i).String())
			}
		}

		if !approved[command] {
			if opts.RequestApproval == nil {
				L.RaiseError("command %q is not approved", command)
				return 0
			}
			allow, always, err := opts.RequestApproval(command, args)
			if err != nil {
				L.RaiseError("could not request approval for command %q: %v", command, err)
				return 0
			}
			if !allow {
				L.RaiseError("command %q was not approved", command)
				return 0
			}
			if always {
				approved[command] = true
			}
		}

		ctx := context.Background()
		cmd := exec.CommandContext(ctx, command, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr

		code := 0
		if err := cmd.Run(); err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				code = exitErr.ExitCode()
			} else {
				code = -1
				stderr.WriteString(err.Error() + "\n")
			}
		}

		L.Push(lua.LNumber(code))
		L.Push(lua.LString(stdout.String()))
		L.Push(lua.LString(stderr.String()))
		return 3
	}))
}
