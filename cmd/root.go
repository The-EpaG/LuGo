package cmd

import (
	"os"

	"github.com/The-EpaG/Lugo/internal/ui"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "lugo",
	Short: "Lugo is a plugin manager",
	Long: `A fast and flexible plugin manager,
built with Go.`,
	SilenceUsage:  true,
	SilenceErrors: true,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		ui.Error(err)
		os.Exit(1)
	}
}
