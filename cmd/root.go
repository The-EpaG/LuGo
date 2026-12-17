package cmd

import (
	_ "embed"
	"fmt"
	"os"
	"runtime/debug"
	"strings"

	"github.com/The-EpaG/LuGo/internal/sandbox"
	"github.com/The-EpaG/LuGo/internal/ui"
	"github.com/spf13/cobra"
)

//go:embed version.txt
var embeddedVersion string

// appVersion defaults to version.txt and can be overridden at build time with:
// -ldflags "-X github.com/The-EpaG/LuGo/cmd.appVersion=1.2.3"
var appVersion = strings.TrimSpace(embeddedVersion)

func buildVersion() string {
	if appVersion != "" && appVersion != "dev" {
		return appVersion
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return appVersion
}

func init() {
	rootCmd.Version = buildVersion()
}

type runOptions struct {
	Debug     bool
	Read      []string
	Write     []string
	Net       bool
	NoSandbox bool
}

var rootCmd = &cobra.Command{
	Use:   "lugo",
	Short: "LuGo is a plugin manager",
	Long: `LuGo (Lua-Go) is a fast and flexible plugin manager,
built with Go.`,
	SilenceUsage:  true,
	SilenceErrors: true,
}

func isInternalCommand(name string) bool {
	switch name {
	case "install", "new", "remove", "list", "update", "upgrade", "help", "completion":
		return true
	}
	return false
}

func parseLeadingOptions(args []string) (runOptions, []string, error) {
	var opts runOptions
	i := 0
	for i < len(args) {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			break
		}
		switch {
		case arg == "--debug":
			opts.Debug = true
			i++
		case arg == "--net":
			opts.Net = true
			i++
		case arg == "--no-sandbox":
			opts.NoSandbox = true
			i++
		case arg == "--read":
			if i+1 >= len(args) {
				return opts, nil, fmt.Errorf("--read requires a directory argument")
			}
			opts.Read = append(opts.Read, args[i+1])
			i += 2
		case strings.HasPrefix(arg, "--read="):
			opts.Read = append(opts.Read, strings.TrimPrefix(arg, "--read="))
			i++
		case arg == "--write":
			if i+1 >= len(args) {
				return opts, nil, fmt.Errorf("--write requires a directory argument")
			}
			opts.Write = append(opts.Write, args[i+1])
			i += 2
		case strings.HasPrefix(arg, "--write="):
			opts.Write = append(opts.Write, strings.TrimPrefix(arg, "--write="))
			i++
		default:
			return opts, args[i:], nil
		}
	}

	return opts, args[i:], nil
}

func Execute() {
	opts, rest, err := parseLeadingOptions(os.Args[1:])
	if err != nil {
		ui.Error(err)
		os.Exit(1)
	}

	if len(rest) > 0 && rest[0] == sandbox.ChildCommand {
		code, err := runExecChild(rest[1:])
		if err != nil {
			ui.Error(err)
			os.Exit(1)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}

	if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") && !isInternalCommand(rest[0]) {
		code, err := runPluginCommand(rest[0], rest[1:], opts)
		if err != nil {
			ui.Error(err)
			os.Exit(1)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}

	rootCmd.SetArgs(rest)
	if err := rootCmd.Execute(); err != nil {
		ui.Error(err)
		os.Exit(1)
	}
}
