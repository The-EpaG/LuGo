package cmd

import (
	"os"
	"strings"

	"github.com/The-EpaG/Lugo/internal/ui"
	"github.com/spf13/cobra"
)

var debugFlag bool

var rootCmd = &cobra.Command{
	Use:   "lugo",
	Short: "Lugo is a plugin manager",
	Long: `A fast and flexible plugin manager,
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

func Execute() {
	args := os.Args[1:]
	filtered := make([]string, 0, len(args))
	for _, arg := range args {
		if arg == "--debug" {
			debugFlag = true
			continue
		}
		filtered = append(filtered, arg)
	}

	if len(filtered) > 0 && !strings.HasPrefix(filtered[0], "-") && !isInternalCommand(filtered[0]) {
		code, err := runPluginCommand(filtered[0], filtered[1:], debugFlag)
		if err != nil {
			ui.Error(err)
			os.Exit(1)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}

	rootCmd.SetArgs(filtered)
	if err := rootCmd.Execute(); err != nil {
		ui.Error(err)
		os.Exit(1)
	}
}
