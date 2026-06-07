//go:build linux

package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/spf13/cobra"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v", err)
		os.Exit(1)
	}
}

func run() error {
	level := slog.LevelInfo
	if DebugEnabled() {
		level = slog.LevelDebug
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr,
		&slog.HandlerOptions{
			Level: level,
		}))

	cmd := &cobra.Command{
		Use:           "husk",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			if DebugEnabled() {
				logger.Debug("debug logging enabled", "command", cmd.CommandPath())
			}
		},
	}

	cmd.AddCommand(
		runCommand(logger),
		podCommand(),
		childCommand(logger),
		pauseCommand(),
	)

	return cmd.Execute()
}
