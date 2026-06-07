//go:build linux

package main

import (
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/spf13/cobra"
	"golang.org/x/sys/unix"
)

type runFlags struct {
	Hostname string
	RootFS   string
}

func (f *runFlags) AddFlags(cmd *cobra.Command) {
	fs := cmd.Flags()
	fs.StringVar(&f.Hostname, "hostname", "", "Container host name")
	fs.StringVar(&f.RootFS, "rootfs", "", "Rootfs to chroot into")
}

func (f *runFlags) ChildFlags() []string {
	fs := []string{"child"}
	if f.Hostname != "" {
		fs = append(fs, "--hostname", f.Hostname)
	}
	if f.RootFS != "" {
		fs = append(fs, "--rootfs", f.RootFS)
	}
	fs = append(fs, "--")
	return fs
}

// run an isolated process, not in a pod
func runCommand(_ *slog.Logger) *cobra.Command {
	opts := runFlags{}

	cmd := &cobra.Command{
		Use: "run",
		RunE: func(cmd *cobra.Command, args []string) error {
			c := exec.Command("/proc/self/exe",
				append(opts.ChildFlags(), args...)...)
			c.SysProcAttr = &syscall.SysProcAttr{
				Cloneflags: unix.CLONE_NEWUTS |
					unix.CLONE_NEWNS |
					unix.CLONE_NEWPID |
					unix.CLONE_NEWIPC,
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
			// UTS namespace
			hostname := opts.Hostname
			if hostname == "" {
				hostname = generateHostname()
			}
			if err := unix.Sethostname([]byte(hostname)); err != nil {
				return fmt.Errorf("setting hostname: %w", err)
			}

			// Mount namespace
			if err := unix.Mount("", "/", "", unix.MS_REC|unix.MS_PRIVATE, ""); err != nil {
				return fmt.Errorf("setting mounts to private: %w", err)
			}

			// Pivot root
			if opts.RootFS != "" {
				rootfs, err := filepath.Abs(opts.RootFS)
				if err != nil {
					return fmt.Errorf("getting absolute rootfs path: %w", err)
				}

				// bind mount rootfs as pivot_root requires this
				err = unix.Mount(rootfs, rootfs, "", unix.MS_BIND|unix.MS_REC, "")
				if err != nil {
					return fmt.Errorf("bind mounting rootfs: %w", err)
				}

				oldRoot := filepath.Join(rootfs, ".oldroot")

				if err := os.MkdirAll(oldRoot, 0700); err != nil {
					return fmt.Errorf("mkdir %s: %w", oldRoot, err)
				}

				if err := unix.PivotRoot(rootfs, oldRoot); err != nil {
					return fmt.Errorf("pivoting root: %w", err)
				}

				if err := os.Chdir("/"); err != nil {
					return fmt.Errorf("chdir /: %w", err)
				}

				if err := unix.Unmount("/.oldroot", unix.MNT_DETACH); err != nil {
					return fmt.Errorf("umount(/.oldrootfs, MNT_DETACH): %w", err)
				}

				if err := os.Remove("/.oldroot"); err != nil {
					return fmt.Errorf("rm /.oldroot: %w", err)
				}
			}

			// Mount /proc
			if err := unix.Mount("proc", "/proc", "proc", 0, ""); err != nil {
				return fmt.Errorf("mounting /proc: %w", err)
			}

			// Mount /dev/mqueue for IPC
			if err := os.MkdirAll("/dev/mqueue", 0755); err != nil {
				return fmt.Errorf("create /dev/mqueue: %w", err)
			}

			if err := unix.Mount("mqueue", "/dev/mqueue", "mqueue", 0, ""); err != nil {
				return fmt.Errorf("mount mqueue: %w", err)
			}

			// Debug: Log namespaces
			if DebugEnabled() {
				debugNamespace(logger, "uts")
				debugNamespace(logger, "pid")
				debugNamespace(logger, "ipc")
			}

			// TODO: Stage 5 Extension Challenge, support --init

			// exec contained process
			arg0, err := exec.LookPath(args[0])
			if err != nil {
				return fmt.Errorf("converting arg0 to absolute path: %w", err)
			}
			return unix.Exec(arg0, args, os.Environ())
		},
	}

	opts.AddFlags(cmd)

	return cmd
}

func debugNamespace(logger *slog.Logger, ns string) {
	v, err := os.Readlink("/proc/self/ns/" + ns)
	if err != nil {
		logger.Error(fmt.Sprintf("ns/%s: readlink error", ns), "error", err)
	} else {
		logger.Debug("ns/"+ns, "namespace", v)
	}
}
