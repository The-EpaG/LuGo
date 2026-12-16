package cmd

import (
	"fmt"

	"github.com/The-EpaG/Lugo/internal/plugin"
	luaruntime "github.com/The-EpaG/Lugo/internal/runtime"
)

func init() {
	rootCmd.PersistentFlags().BoolVar(&debugFlag, "debug", false, "Show DEBUG logs from plugins")
}

func runPluginCommand(name string, args []string, debug bool) (int, error) {
	plugins, err := plugin.ListPlugins()
	if err != nil {
		return 0, fmt.Errorf("could not list installed plugins: %w", err)
	}

	for _, p := range plugins {
		if p.Command() == name && p.Path != nil {
			return luaruntime.Run(*p.Path, args, luaruntime.Options{Debug: debug})
		}
	}

	return 0, fmt.Errorf("unknown command %q: no installed plugin provides it (run 'lugo list' to see installed plugins)", name)
}
