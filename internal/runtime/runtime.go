package runtime

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	lua "github.com/yuin/gopher-lua"
)

const (
	LogLevelDebug = 1
	LogLevelInfo  = 2
	LogLevelError = 3
)

type Options struct {
	Debug bool
	Out   io.Writer
	Err   io.Writer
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
	L := lua.NewState()
	defer L.Close()

	registerHostAPI(L, opts)

	if err := L.DoFile(mainFile); err != nil {
		return 0, fmt.Errorf("failed to load %s: %w", mainFile, err)
	}

	createFn := L.GetGlobal("Create")
	if createFn == lua.LNil {
		return 0, fmt.Errorf("plugin %s does not define Create(args)", pluginPath)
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

	switch v := ret.(type) {
	case *lua.LNilType:
		return 0, nil
	case lua.LNumber:
		return int(v), nil
	default:
		return 0, fmt.Errorf("Create must return a number or nil, got %s", ret.Type().String())
	}
}

func registerHostAPI(L *lua.LState, opts Options) {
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
}
