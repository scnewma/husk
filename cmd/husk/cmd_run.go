//go:build linux

package main

import (
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"syscall"

	"github.com/spf13/cobra"
	"golang.org/x/sys/unix"
)

type runFlags struct {
	Hostname string
}

func (f *runFlags) AddFlags(cmd *cobra.Command) {
	fs := cmd.Flags()
	fs.StringVar(&f.Hostname, "hostname", "", "Container host name")
}

func (f *runFlags) ChildFlags() []string {
	fs := []string{"child"}
	if f.Hostname != "" {
		fs = append(fs, "--hostname", f.Hostname)
	}
	fs = append(fs, "--")
	return fs
}

func runCommand(_ *slog.Logger) *cobra.Command {
	opts := runFlags{}

	cmd := &cobra.Command{
		Use: "run",
		RunE: func(cmd *cobra.Command, args []string) error {
			c := exec.Command("/proc/self/exe",
				append(opts.ChildFlags(), args...)...)
			c.SysProcAttr = &syscall.SysProcAttr{
				Cloneflags: unix.CLONE_NEWUTS | unix.CLONE_NEWNS,
			}
			c.Stdin = os.Stdin
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			return c.Run()
		},
	}

	opts.AddFlags(cmd)

	return cmd
}

func childCommand(logger *slog.Logger) *cobra.Command {
	logger = logger.With("process", "child")
	opts := runFlags{}

	cmd := &cobra.Command{
		Use:    "child",
		Hidden: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if opts.Hostname != "" {
				unix.Sethostname([]byte(opts.Hostname))
			}

			if err := unix.Mount("", "/", "", unix.MS_REC|unix.MS_PRIVATE, ""); err != nil {
				return fmt.Errorf("setting mounts to private: %w", err)
			}

			if DebugEnabled() {
				path, err := os.Readlink("/proc/self/ns/uts")
				if err != nil {
					logger.Error("ns/uts: readlink error", "error", err)
				} else {
					logger.Debug("ns/uts", "namespace", path)
				}
			}

			c := exec.Command(args[0], args[1:]...)
			c.Stdin = os.Stdin
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			return c.Run()
		},
	}

	opts.AddFlags(cmd)

	return cmd
}
