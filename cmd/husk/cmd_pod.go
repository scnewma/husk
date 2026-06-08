//go:build linux

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/sys/unix"
)

const (
	bridgeName = "husk0"
	gatewayIP  = "10.88.0.1"
	bridgeCIDR = gatewayIP + "/16"
)

func podCommand() *cobra.Command {
	pod := &cobra.Command{
		Use: "pod",
	}

	pod.AddCommand(
		podCreateCommand(),
		podListCommand(),
		podRemoveCommand(),
		podRunCommand(),
		podJoinCommand(),
		podChildCommand(),
	)

	return pod
}

type PodState struct {
	Name      string    `json:"name"`
	PausePID  int       `json:"pause_pid"`
	CreatedAt time.Time `json:"created_at"`
	HostIf    string    `json:"host_if"`
	PodIf     string    `json:"pod_if"`
}

func podCreateCommand() *cobra.Command {
	return &cobra.Command{
		Use:  "create",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var err error

			podName := args[0]
			if err := validatePodName(podName); err != nil {
				return err
			}

			podDir := podDir(podName)

			c := exec.Command("/proc/self/exe", "pause")
			c.SysProcAttr = &syscall.SysProcAttr{
				Cloneflags: unix.CLONE_NEWNET | unix.CLONE_NEWIPC | unix.CLONE_NEWUTS,
				Setsid:     true, // new session
			}

			// check duplicate pod name
			if _, err := os.Stat(podDir); err == nil {
				return fmt.Errorf("pod already exists: %s", podName)
			}

			// TODO: this does no sort of health check to make
			// sure the command spawned and is running
			if err := c.Start(); err != nil {
				return fmt.Errorf("starting pause child: %w", err)
			}

			pid := c.Process.Pid

			// Set Up Pod Network
			if err := EnsureBridge(bridgeName, bridgeCIDR); err != nil {
				return err
			}
			hostif, podif := podInterfaceNames(podName)
			if err := CreateVethPair(hostif, podif); err != nil {
				return err
			}
			if err := AttachToBridge(hostif, bridgeName); err != nil {
				return err
			}
			if err := ConfigurePodif(podif, pid, "10.88.0.2/16", gatewayIP); err != nil {
				return err
			}
			if err := SetupMasquerade(); err != nil {
				return err
			}

			// save pod state
			err = func() error {
				state := PodState{
					Name:     podName,
					PausePID: pid,
					HostIf:   hostif,
					// before it's renamed to eth0 in the pod
					PodIf:     podif,
					CreatedAt: time.Now(),
				}
				if err := os.MkdirAll(podDir, 0755); err != nil {
					return fmt.Errorf("mkdir %s: %w", podDir, err)
				}
				path := filepath.Join(podDir, "pod.json")
				buf, err := json.Marshal(state)
				if err != nil {
					return fmt.Errorf("marshaling pod state: %w", err)
				}
				if err := os.WriteFile(path, buf, 0644); err != nil {
					return fmt.Errorf("writing %s: %w", path, err)
				}
				return nil
			}()
			if err != nil {
				// cleanup
				c.Process.Signal(syscall.SIGTERM)

				return err
			}

			// no Wait(), disowning process
			return nil
		},
	}
}

type PodRunFlags struct {
	PodName string
	RootFS  string
}

func (f *PodRunFlags) AddFlags(cmd *cobra.Command) {
	fs := cmd.Flags()
	fs.StringVar(&f.RootFS, "rootfs", "", "Rootfs to chroot into")
	fs.StringVar(&f.PodName, "pod", "", "Pod to add process into")
	if err := cmd.MarkFlagRequired("pod"); err != nil {
		panic(err)
	}
}

func (f *PodRunFlags) ChildFlags(subcommand string) []string {
	fs := []string{"pod", subcommand, "--pod", f.PodName}
	if f.RootFS != "" {
		fs = append(fs, "--rootfs", f.RootFS)
	}
	fs = append(fs, "--")
	return fs
}

// staged execution to properly set namespaces
//
// run
//
// -> joiner (join pod namespaces)
//
//	-> child (create NEWNS | NEWPID)
func podRunCommand() *cobra.Command {
	var fs PodRunFlags
	var (
		memFlag string
		cpuFlag int
	)

	cmd := &cobra.Command{
		Use: "run",
		RunE: func(cmd *cobra.Command, args []string) error {
			containerID := generateName()

			if fs.RootFS != "" {
				overlay, err := NewOverlay(containerID, fs.RootFS)
				if err != nil {
					return fmt.Errorf("preparing overlayfs: %w", err)
				}

				if err := overlay.Mount(); err != nil {
					return err
				}
				fs.RootFS = overlay.MergedDir

				defer func() {
					if err := overlay.Unmount(); err != nil {
						fmt.Fprintf(os.Stderr, "unmount overlay: %v", err)
					}
				}()
			}

			cgroups, err := CreateCgroups(containerID, memFlag, cpuFlag)
			if err != nil {
				return err
			}
			defer func() {
				// This isn't perfect cleanup. If any processes are still
				// in the cgroup, it will fail to remove
				if err := cgroups.Remove(); err != nil {
					fmt.Fprintf(os.Stderr, "remove cgroups: %v", err)
				}
			}()

			c := exec.Command("/proc/self/exe",
				append(fs.ChildFlags("join"), args...)...)
			c.Stdin = os.Stdin
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr

			if err := c.Start(); err != nil {
				return err
			}

			if err := cgroups.AddProc(c.Process.Pid); err != nil {
				_ = c.Process.Kill()
				return err
			}

			return c.Wait()
		},
	}

	fs.AddFlags(cmd)
	cmd.Flags().StringVar(&memFlag, "memory", "", "The amount of memory the container can use")
	cmd.Flags().IntVar(&cpuFlag, "cpus", -1, "The amount of cpus the container can use")

	return cmd
}

func podJoinCommand() *cobra.Command {
	var fs PodRunFlags

	cmd := &cobra.Command{
		Use:    "join",
		Hidden: true,
		Args:   cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pod, err := readPod(fs.PodName)
			if err != nil {
				return err
			}

			// check pause process health
			proc, err := os.FindProcess(pod.PausePID)
			if err != nil {
				return fmt.Errorf("pod pause proc (%d) not running: %w", pod.PausePID, err)
			}
			if err := proc.Signal(syscall.Signal(0)); err != nil {
				return fmt.Errorf("pod pause proc (%d) not running: %w", pod.PausePID, err)

			}

			// setns only affects current thread, we need to
			// lock thread to ensure that all setns calls and
			// the exec.Command are on the same thread
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()

			namespaces := []struct {
				ns     string
				nstype int
			}{
				{"net", unix.CLONE_NEWNET},
				{"ipc", unix.CLONE_NEWIPC},
				{"uts", unix.CLONE_NEWUTS},
			}
			for _, ns := range namespaces {
				path := fmt.Sprintf("/proc/%d/ns/%s", pod.PausePID, ns.ns)
				fd, err := os.Open(path)
				if err != nil {
					return fmt.Errorf("opening ns fd %s: %w", path, err)
				}

				if err := unix.Setns(int(fd.Fd()), ns.nstype); err != nil {
					fd.Close()
					return fmt.Errorf("setns(%s): %w", ns.ns, err)
				}

				if err := fd.Close(); err != nil {
					return fmt.Errorf("closing ns fd %s: %w", path, err)
				}
			}

			// spawn child with new mount/pid ns
			c := exec.Command("/proc/self/exe",
				append(fs.ChildFlags("child"), args...)...)
			c.SysProcAttr = &syscall.SysProcAttr{
				Cloneflags: unix.CLONE_NEWNS |
					unix.CLONE_NEWPID,
			}
			c.Stdin = os.Stdin
			c.Stdout = os.Stdout
			c.Stderr = os.Stderr
			return c.Run()
		},
	}

	fs.AddFlags(cmd)

	return cmd
}

func podChildCommand() *cobra.Command {
	var fs PodRunFlags

	cmd := &cobra.Command{
		Use:    "child",
		Hidden: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			// Mount namespace
			if err := unix.Mount("", "/", "", unix.MS_REC|unix.MS_PRIVATE, ""); err != nil {
				return fmt.Errorf("setting mounts to private: %w", err)
			}

			// Pivot root
			if fs.RootFS != "" {
				rootfs, err := filepath.Abs(fs.RootFS)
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

			// exec contained process
			arg0, err := exec.LookPath(args[0])
			if err != nil {
				return fmt.Errorf("converting arg0 to absolute path: %w", err)
			}
			return unix.Exec(arg0, args, os.Environ())
		},
	}

	fs.AddFlags(cmd)

	return cmd
}

func podListCommand() *cobra.Command {
	var outputJSON bool

	cmd := &cobra.Command{
		Use: "ls",
		RunE: func(cmd *cobra.Command, args []string) error {
			podFiles, err := filepath.Glob(PodsDir + "/*/pod.json")
			if err != nil {
				return fmt.Errorf("glob pod.json: %w", err)
			}

			if len(podFiles) == 0 {
				return nil
			}

			var states []PodState
			for _, path := range podFiles {
				podName := filepath.Base(filepath.Dir(path))

				state, err := readPod(podName)
				if err != nil {
					return err
				}
				states = append(states, state)

			}

			if outputJSON {
				if err := json.NewEncoder(os.Stdout).Encode(states); err != nil {
					return err
				}
				return nil
			}

			w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "NAME\tPAUSE PID\tHOST IF\tCREATED")
			for _, state := range states {
				fmt.Fprintf(w, "%s\t%d\t%s\t%s\n", state.Name, state.PausePID, state.HostIf, humanReadable(time.Since(state.CreatedAt)))
			}

			return w.Flush()
		},
	}

	cmd.Flags().BoolVar(&outputJSON, "json", false, "Output JSON")

	return cmd
}

func podRemoveCommand() *cobra.Command {
	return &cobra.Command{
		Use:  "rm",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			podName := args[0]
			if err := validatePodName(podName); err != nil {
				return err
			}

			state, err := readPod(podName)
			if err != nil {
				return err
			}

			proc, err := os.FindProcess(state.PausePID)
			if err != nil {
				return fmt.Errorf("finding process for pause id pid %d: %w", state.PausePID, err)
			}

			if err := proc.Signal(syscall.SIGTERM); err != nil {
				return fmt.Errorf("SIGTERM %d: %w", state.PausePID, err)
			}

			if err := DeleteVeth(state.HostIf); err != nil {
				return err
			}
			if err := CleanupMasquerade(); err != nil {
				return err
			}

			return os.RemoveAll(podDir(podName))
		},
	}
}

func pauseCommand() *cobra.Command {
	// the pause process just exists to keep the namespaces alive
	return &cobra.Command{
		Use:    "pause",
		Hidden: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			ch := make(chan os.Signal, 1)
			signal.Notify(ch, syscall.SIGTERM, syscall.SIGINT)

			<-ch
			return nil
		},
	}
}

func humanReadable(d time.Duration) string {
	if d < 0 {
		d = -d
	}

	type unit struct {
		name     string
		duration time.Duration
	}

	units := []unit{
		{"day", 24 * time.Hour},
		{"hour", time.Hour},
		{"minute", time.Minute},
		{"second", time.Second},
	}

	for _, u := range units {
		if d >= u.duration {
			n := int(d / u.duration)

			name := u.name
			if n != 1 {
				name += "s"
			}

			return fmt.Sprintf("%d %s ago", n, name)
		}
	}

	return "just now"
}

func validatePodName(name string) error {
	if name == "" || name == "." || name == ".." {
		return fmt.Errorf("invalid pod name: %q", name)
	}
	for _, r := range name {
		if !(r == '-' || r == '_' || r == '.' ||
			(r >= 'a' && r <= 'z') ||
			(r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9')) {
			return fmt.Errorf("invalid pod name: %q", name)
		}
	}
	return nil
}

func podDir(podName string) string {
	return filepath.Join(PodsDir, podName)
}

func readPod(podName string) (PodState, error) {
	var state PodState

	// we need to call this here in case someone writes a file
	// that has an invalid name so that we don't escalate
	if err := validatePodName(podName); err != nil {
		return state, err
	}

	path := filepath.Join(podDir(podName), "pod.json")
	buf, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return state, fmt.Errorf("No such pod: %s", podName)
	} else if err != nil {
		return state, err
	}
	if err := json.Unmarshal(buf, &state); err != nil {
		return state, fmt.Errorf("unmarshaling %s json: %w", path, err)
	}
	return state, nil
}

func podInterfaceNames(podName string) (hostIf string, podIf string) {
	sum := sha256.Sum256([]byte(podName))
	suffix := hex.EncodeToString(sum[:])[:8]
	return "vh" + suffix, "vp" + suffix
}
