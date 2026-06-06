//go:build linux

package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"

	"github.com/spf13/cobra"
)

func main() {
	if err := run(); err != nil {
		exitErr := &exec.ExitError{}
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.ExitCode())
		}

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
		Use: "husk",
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
	)

	return cmd.Execute()
}
