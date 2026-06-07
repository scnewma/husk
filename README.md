# Build Your Own Pod Runtime

This project is a guided learning path for building a tiny Podman-like runtime.

The goal is not to build a production container engine. The goal is to understand the Linux isolation primitives that make containers work: namespaces, mounts, root filesystems, cgroups, and simple pod networking.

You'll build a CLI called `husk` that can eventually do this:

```sh
sudo husk pod create demo
sudo husk run --pod demo --rootfs ./rootfs-a /bin/sh
sudo husk run --pod demo --rootfs ./rootfs-b /bin/sh
sudo husk pod rm demo
```

Containers in the same pod will share selected namespaces, especially network, IPC, and UTS.

## Ground rules

- Implement the isolation bits yourself.
- Avoid container runtime libraries.
- It is fine to use `golang.org/x/sys/unix`.
- It is fine to shell out to `ip` for early networking.
- Start rootful with `sudo`; add rootless/user namespaces later.
- Prefer correctness and learning over feature count.

## Suggested stack

Use Go for the CLI and runtime code.

Useful packages:

```txt
golang.org/x/sys/unix
os/exec
os
path/filepath
encoding/json
```

Optional later:

```txt
github.com/vishvananda/netlink
```

## Learning roadmap

Each stage has:

- a goal
- a target command
- implementation hints
- success checks
- extension challenges

Do not skip the checks. The checks are the point.

---

# Stage 0: Project skeleton

## Goal

Create a small CLI with subcommands.

## Target command

```sh
husk --help
husk run --help
husk pod --help
```

## Tasks

Create a Go module and a basic CLI structure.

Suggested layout:

```txt
husk/
├── cmd/husk/main.go
├── internal/cli/
├── internal/runtime/
├── internal/state/
├── internal/netns/
└── go.mod
```

Keep it simple. A hand-written argument parser is fine at first.

## Success check

```sh
go test ./...
go run ./cmd/husk --help
```

## Extension challenge

Add structured errors so failures say what went wrong and what command failed.

---

# Stage 1: Run a normal process

## Goal

Make `husk run` execute a command without isolation.

## Target command

```sh
husk run /bin/echo hello
```

Expected output:

```txt
hello
```

## Tasks

Implement `run` as a wrapper around `exec.Command`.

Forward:

- stdin
- stdout
- stderr
- exit code

## Success checks

```sh
husk run /bin/sh -c 'echo $$'
husk run /bin/sh -c 'exit 42'; echo $?
```

The second command should exit with `42`.

## What you should learn

Before isolation, a container runner is just a process supervisor.

---

# Stage 2: New UTS namespace

## Goal

Run a command with its own hostname namespace.

## Target command

```sh
sudo husk run --hostname tinybox /bin/hostname
```

Expected output:

```txt
tinybox
```

The host's hostname should not change.

## Tasks

Use `clone` flags through Go's `SysProcAttr`:

```go
Cloneflags: unix.CLONE_NEWUTS
```

In the child, call:

```go
unix.Sethostname([]byte(hostname))
```

This may require a small re-exec pattern:

```txt
parent: husk run ...
child:  husk child ...
```

The parent starts a child with namespace flags. The child configures namespaces and then execs the requested command.

## Success checks

```sh
host_before=$(hostname)
sudo husk run --hostname tinybox hostname
hostname
```

The final `hostname` should still match `$host_before`.

## What you should learn

UTS namespaces isolate hostname/domainname.

## Extension challenge

Add `--debug` and print the namespace inode:

```sh
readlink /proc/self/ns/uts
```

Compare host and container values.

---

# Stage 3: New mount namespace

## Goal

Give the child its own mount namespace.

## Target command

```sh
sudo husk run --mountns /bin/sh -c 'mount | head'
```

## Tasks

Start the child with:

```go
CLONE_NEWNS
```

Inside the child, make mounts private:

```go
mount("", "/", "", MS_REC|MS_PRIVATE, "")
```

This prevents mount changes from propagating back to the host.

## Success check

Inside the child, mount a tmpfs:

```sh
sudo husk run --mountns /bin/sh -c 'mkdir -p /tmp/husk-test && mount -t tmpfs tmpfs /tmp/husk-test && mount | grep husk-test'
mount | grep husk-test
```

The host should not show the `husk-test` mount.

## What you should learn

Mount namespaces isolate the mount table, but propagation rules matter.

---

# Stage 4: Chroot into a root filesystem

## Goal

Run a command inside a provided root filesystem.

## Target command

```sh
sudo husk run --rootfs ./rootfs /bin/sh
```

## Tasks

Prepare a rootfs. For example, use an Alpine minirootfs extracted into `./rootfs`.

Inside the child:

1. enter a new mount namespace
2. make `/` private
3. bind mount the rootfs onto itself
4. `chroot` into it
5. `chdir("/")`
6. exec the command

Pseudo-flow:

```txt
mount --bind ./rootfs ./rootfs
chroot ./rootfs
chdir /
exec /bin/sh
```

## Success checks

```sh
sudo husk run --rootfs ./rootfs /bin/sh -c 'cat /etc/os-release'
sudo husk run --rootfs ./rootfs /bin/sh -c 'ls /'
```

You should see the rootfs's files, not the host's.

## What you should learn

A container needs a filesystem view. `chroot` is a useful first step, but it is not the full container story.

## Extension challenge

Replace `chroot` with `pivot_root` later. Keep `chroot` first so you understand the difference.

---

# Stage 5: PID namespace and `/proc`

## Goal

Make the container process see itself as PID 1.

## Target command

```sh
sudo husk run --rootfs ./rootfs --pidns /bin/sh -c 'echo $$; ps'
```

Expected:

```txt
1
```

## Tasks

Start the child with:

```go
CLONE_NEWPID
```

Important: the process created with `CLONE_NEWPID` becomes PID 1 inside the new namespace only after it is forked. This usually means:

```txt
husk parent
  -> husk child with CLONE_NEWPID
      -> configure rootfs
      -> mount /proc
      -> exec command
```

After entering the rootfs, mount proc:

```go
mount("proc", "/proc", "proc", 0, "")
```

## Success checks

```sh
sudo husk run --rootfs ./rootfs --pidns /bin/sh -c 'echo pid=$$; readlink /proc/self/ns/pid'
readlink /proc/self/ns/pid
```

The namespace IDs should differ.

## What you should learn

PID namespaces affect process numbering. `/proc` must be mounted from inside the new PID namespace to show the right process view.

## Extension challenge

Add an optional init-wrapper mode:

```sh
sudo husk run --init --rootfs ./rootfs /bin/sh
```

In normal Stage 5 mode, `husk child` should `exec` the requested command, so the requested command becomes PID 1 and your Go setup process disappears.

With `--init`, do the opposite: keep a tiny `husk init` process as PID 1, start the requested command as its child, forward signals to it, reap zombies with `waitpid`, and exit with the child command's exit code.

Expected process shapes:

```txt
normal mode:
  PID 1: /bin/sh

--init mode:
  PID 1: husk init
  PID 2: /bin/sh
```

---

# Stage 6: Minimal isolated container

## Goal

Combine UTS, mount, PID, and IPC namespaces.

## Target command

```sh
sudo husk run \
  --rootfs ./rootfs \
  --hostname tinybox \
  /bin/sh
```

## Tasks

Default `husk run --rootfs` should use:

```txt
CLONE_NEWNS
CLONE_NEWUTS
CLONE_NEWPID
CLONE_NEWIPC
```

Inside the child:

1. make mounts private
2. set hostname
3. prepare rootfs
4. mount `/proc`
5. exec command

## Success checks

Inside the container:

```sh
hostname
echo $$
mount | grep proc
ls /
```

From the host, verify hostname and mounts did not change.

## What you should learn

A basic container is a normal Linux process with a carefully configured namespace and filesystem environment.

---

# Stage 7: Pod namespace holder

## Goal

Create a pod as a long-running process that owns shared namespaces.

## Target commands

```sh
sudo husk pod create demo
sudo husk pod ls
sudo husk pod rm demo
```

## Tasks

When creating a pod, start a tiny `pause` child process with shared pod namespaces:

```txt
CLONE_NEWNET
CLONE_NEWIPC
CLONE_NEWUTS
```

The pause process can just sleep until it receives SIGTERM.

Store pod state:

```txt
/var/lib/husk/pods/demo/
├── pod.json
└── pause.pid
```

Example `pod.json`:

```json
{
  "name": "demo",
  "pause_pid": 1234,
  "created_at": "2026-06-05T00:00:00Z"
}
```

## Success checks

```sh
sudo husk pod create demo
sudo test -d /var/lib/husk/pods/demo
sudo kill -0 $(sudo cat /var/lib/husk/pods/demo/pause.pid)
sudo husk pod rm demo
```

## What you should learn

Namespaces live as long as at least one process is inside them. Pod runtimes use a pause process to keep shared namespaces alive.

---

# Stage 8: Join pod namespaces

## Goal

Run containers that join an existing pod's namespaces.

## Target commands

```sh
sudo husk pod create demo
sudo husk run --pod demo --rootfs ./rootfs /bin/hostname
sudo husk run --pod demo --rootfs ./rootfs /bin/hostname
```

Both should see the same hostname namespace.

## Tasks

Before setting up container-specific isolation, join the pod namespaces with `setns`:

```txt
/proc/<pause-pid>/ns/net
/proc/<pause-pid>/ns/ipc
/proc/<pause-pid>/ns/uts
```

Then create container-specific namespaces:

```txt
CLONE_NEWNS
CLONE_NEWPID
```

Be careful: joining namespaces and creating new namespaces often requires a staged child/re-exec flow.

Suggested flow:

```txt
parent
  -> joiner child
      setns pod net/ipc/uts
      -> container child with new mount/pid namespaces
          setup rootfs
          mount proc
          exec command
```

## Success checks

```sh
sudo husk pod create demo
sudo husk run --pod demo --rootfs ./rootfs /bin/sh -c 'readlink /proc/self/ns/uts; readlink /proc/self/ns/net'
sudo husk run --pod demo --rootfs ./rootfs /bin/sh -c 'readlink /proc/self/ns/uts; readlink /proc/self/ns/net'
```

The UTS and net namespace IDs should match between containers.

The PID namespace IDs should differ unless you intentionally implement shared PID pods.

## What you should learn

Pods are mostly namespace sharing plus lifecycle management.

---

# Stage 9: Loopback networking in the pod

## Goal

Bring up loopback inside the pod network namespace.

## Target command

```sh
sudo ./husk pod run --pod demo --rootfs ./rootfs -- /bin/sh -c 'ip link show lo'
```

## Tasks

When creating the pod, bring up `lo` inside the pod netns.

Early implementation can shell out:

```sh
nsenter -t <pause-pid> -n ip link set lo up
```

Or implement it with netlink later.

## Success check

First verify loopback works inside a pod container:

```sh
sudo ./husk pod run --pod demo --rootfs ./rootfs -- /bin/sh -c '
  ip link show lo
  ping -c 1 127.0.0.1
'
```

Then verify two containers are in the same network namespace:

```sh
sudo ./husk pod run --pod demo --rootfs ./rootfs -- /bin/sh -c 'readlink /proc/self/ns/net'
sudo ./husk pod run --pod demo --rootfs ./rootfs -- /bin/sh -c 'readlink /proc/self/ns/net'
```

The namespace IDs should match.

Optional stronger check: run a tiny HTTP server in one container and fetch it from another over `127.0.0.1`. Alpine minirootfs may not include the needed BusyBox applets by default, so install extras into the rootfs from the host first:

```sh
sudo cp /etc/resolv.conf ./rootfs/etc/resolv.conf
sudo chroot ./rootfs apk update
sudo chroot ./rootfs apk add busybox-extras
```

In terminal 1:

```sh
sudo ./husk pod run --pod demo --rootfs ./rootfs -- /bin/sh -c '
  mkdir -p /tmp/www
  echo hello-from-pod > /tmp/www/index.html
  httpd -f -p 127.0.0.1:8080 -h /tmp/www
'
```

In terminal 2:

```sh
sudo ./husk pod run --pod demo --rootfs ./rootfs -- /bin/sh -c 'wget -O- http://127.0.0.1:8080'
```

Expected output:

```txt
hello-from-pod
```

They should communicate over localhost because they share a network namespace.

## What you should learn

In a shared network namespace, `localhost` is shared too.

---

# Stage 10: Host-to-pod networking

## Goal

Give each pod an IP address on a simple host bridge, implemented from code.

For this learning stage, shell out to `ip`, `nsenter`, `sysctl`, and `iptables`. Later you can replace this with netlink/nftables libraries.

The target network looks like this:

```txt
host netns:
  husk0       10.88.0.1/16
    |
  vh-<pod>    host side of veth
    |
    | virtual ethernet cable
    |
pod netns:
  eth0        10.88.0.x/16
  default via 10.88.0.1
```

---

## Stage 10.1: Add a command runner

Create a helper for invoking host networking tools:

```go
func runCmd(name string, args ...string) error {
	c := exec.Command(name, args...)
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	if err := c.Run(); err != nil {
		return fmt.Errorf("%s %v: %w", name, args, err)
	}
	return nil
}
```

For commands where failure is okay, add:

```go
func tryRunCmd(name string, args ...string) {
	_ = runCmd(name, args...)
}
```

---

## Stage 10.2: Ensure the host bridge exists

Implement:

```go
const (
	bridgeName = "husk0"
	bridgeCIDR = "10.88.0.1/16"
)

func ensureBridge() error {
	if err := exec.Command("ip", "link", "show", bridgeName).Run(); err == nil {
		_ = runCmd("ip", "link", "set", bridgeName, "up")
		return nil
	}

	if err := runCmd("ip", "link", "add", bridgeName, "type", "bridge"); err != nil {
		return err
	}
	if err := runCmd("ip", "addr", "add", bridgeCIDR, "dev", bridgeName); err != nil {
		return err
	}
	if err := runCmd("ip", "link", "set", bridgeName, "up"); err != nil {
		return err
	}
	return nil
}
```

Call this from `pod create` after the pause process starts.

---

## Stage 10.3: Generate safe interface names

Linux interface names are limited to 15 characters. Do not use the raw pod name directly.

Implement something like:

```go
func podInterfaceNames(podName string) (hostIf string, podIf string) {
	sum := sha256.Sum256([]byte(podName))
	suffix := hex.EncodeToString(sum[:])[:8]
	return "vh" + suffix, "vp" + suffix
}
```

Examples:

```txt
host side: vh1a2b3c4d
pod side:  vp1a2b3c4d
```

---

## Stage 10.4: Create and attach the veth pair

Implement the host-side half:

```go
func createVeth(hostIf, podIf string) error {
	// Clean up from a previous failed create. Deleting one side deletes the pair.
	tryRunCmd("ip", "link", "del", hostIf)

	if err := runCmd("ip", "link", "add", hostIf, "type", "veth", "peer", "name", podIf); err != nil {
		return err
	}
	if err := runCmd("ip", "link", "set", hostIf, "master", bridgeName); err != nil {
		return err
	}
	if err := runCmd("ip", "link", "set", hostIf, "up"); err != nil {
		return err
	}
	return nil
}
```

---

## Stage 10.5: Move the pod side into the pause netns

Implement:

```go
func moveVethToPod(podIf string, pausePID int) error {
	return runCmd("ip", "link", "set", podIf, "netns", strconv.Itoa(pausePID))
}
```

After this, `podIf` no longer exists in the host network namespace.

---

## Stage 10.6: Configure `eth0` inside the pod netns

Use `nsenter` for now:

```go
func nsenterNet(pausePID int, args ...string) error {
	full := append([]string{"-t", strconv.Itoa(pausePID), "-n"}, args...)
	return runCmd("nsenter", full...)
}

func configurePodInterface(pausePID int, podIf string, podIP string) error {
	if err := nsenterNet(pausePID, "ip", "link", "set", podIf, "name", "eth0"); err != nil {
		return err
	}
	if err := nsenterNet(pausePID, "ip", "addr", "add", podIP+"/16", "dev", "eth0"); err != nil {
		return err
	}
	if err := nsenterNet(pausePID, "ip", "link", "set", "eth0", "up"); err != nil {
		return err
	}
	if err := nsenterNet(pausePID, "ip", "link", "set", "lo", "up"); err != nil {
		return err
	}
	if err := nsenterNet(pausePID, "ip", "route", "add", "default", "via", "10.88.0.1"); err != nil {
		return err
	}
	return nil
}
```

For the first version, hardcode:

```go
podIP := "10.88.0.2"
```

Later, store allocated pod IPs in `pod.json`.

---

## Stage 10.7: Wire it into `pod create`

After the pause process starts and before writing pod state:

```go
func setupPodNetwork(podName string, pausePID int, podIP string) error {
	if err := ensureBridge(); err != nil {
		return err
	}

	hostIf, podIf := podInterfaceNames(podName)

	if err := createVeth(hostIf, podIf); err != nil {
		return err
	}
	if err := moveVethToPod(podIf, pausePID); err != nil {
		return err
	}
	if err := configurePodInterface(pausePID, podIf, podIP); err != nil {
		return err
	}
	return nil
}
```

In `pod create`:

```go
podIP := "10.88.0.2"
if err := setupPodNetwork(podName, c.Process.Pid, podIP); err != nil {
	_ = c.Process.Signal(syscall.SIGTERM)
	return fmt.Errorf("setup pod network: %w", err)
}
```

Also add fields to pod state:

```go
type PodState struct {
	Name      string    `json:"name"`
	PausePID  int       `json:"pause_pid"`
	PodIP     string    `json:"pod_ip"`
	HostIf    string    `json:"host_if"`
	CreatedAt time.Time `json:"created_at"`
}
```

---

## Stage 10.8: Clean up networking in `pod rm`

Before removing pod state, delete the host side of the veth pair:

```go
func cleanupPodNetwork(state PodState) {
	if state.HostIf != "" {
		tryRunCmd("ip", "link", "del", state.HostIf)
	}
}
```

Call it from `pod rm` after reading state:

```go
cleanupPodNetwork(state)
```

Deleting one side of a veth pair deletes the whole pair. The bridge can remain.

---

## Stage 10.9: Add forwarding and NAT from code

For outbound internet, add:

```go
func enableForwardingAndNAT() error {
	if err := runCmd("sysctl", "-w", "net.ipv4.ip_forward=1"); err != nil {
		return err
	}

	// Avoid duplicate NAT rules if possible.
	check := exec.Command("iptables", "-t", "nat", "-C", "POSTROUTING", "-s", "10.88.0.0/16", "!", "-o", bridgeName, "-j", "MASQUERADE")
	if err := check.Run(); err == nil {
		return nil
	}

	return runCmd("iptables", "-t", "nat", "-A", "POSTROUTING", "-s", "10.88.0.0/16", "!", "-o", bridgeName, "-j", "MASQUERADE")
}
```

Call it from `pod create` after `ensureBridge`.

For a learning runtime, it is okay to leave the NAT rule installed globally. Later, add a `husk network cleanup` command.

---

## Stage 10.10: Verify through husk only

```sh
sudo ./husk pod create demo
sudo ./husk pod run --pod demo --rootfs ./rootfs -- /bin/sh -c 'ip addr show eth0; ip route; ping -c 1 10.88.0.1'
sudo ./husk pod run --pod demo --rootfs ./rootfs -- /bin/sh -c 'ping -c 1 1.1.1.1'
```

If IP ping works but DNS does not, copy resolver config into your rootfs or add a later stage for generating `/etc/resolv.conf`.

## What you should learn

Container networking is normal Linux networking: bridges, veth pairs, routes, forwarding, and NAT.

# Stage 11: Writable container layers

## Goal

Give each container its own writable filesystem layer.

## Target command

```sh
sudo husk run --rootfs ./rootfs /bin/sh -c 'echo hi > /tmp/file'
```

The original rootfs should remain unchanged.

## Tasks

Use overlayfs:

```txt
/var/lib/husk/containers/<id>/
├── upper/
├── work/
└── merged/
```

Mount:

```sh
mount -t overlay overlay \
  -o lowerdir=<rootfs>,upperdir=<upper>,workdir=<work> \
  <merged>
```

Then chroot or pivot into `merged`.

## Success checks

```sh
sudo husk run --rootfs ./rootfs /bin/sh -c 'echo hi > /tmp/husk-file'
test ! -f ./rootfs/tmp/husk-file
```

## What you should learn

Images are usually read-only; containers write to a separate layer.

---

# Stage 12: Cgroups

## Goal

Add basic resource limits.

## Target command

```sh
sudo husk run --memory 128M --pids 64 --rootfs ./rootfs /bin/sh
```

## Tasks

Use cgroup v2.

Create:

```txt
/sys/fs/cgroup/husk/<container-id>/
```

Write settings:

```txt
memory.max
pids.max
cpu.max
cgroup.procs
```

Add the container process to `cgroup.procs`.

## Success checks

Inside or outside the container, inspect:

```sh
cat /sys/fs/cgroup/husk/<container-id>/memory.max
cat /sys/fs/cgroup/husk/<container-id>/pids.max
```

Try a fork bomb only in a disposable VM if you test `pids.max`.

## What you should learn

Namespaces isolate views. Cgroups control resource usage.

---

# Stage 13: Container state and lifecycle

## Goal

Track containers and support basic lifecycle commands.

## Target commands

```sh
sudo husk ps
sudo husk stop <container-id>
sudo husk rm <container-id>
```

## Tasks

Store container state:

```txt
/var/lib/husk/containers/<id>/
├── container.json
├── stdout.log
├── stderr.log
├── upper/
├── work/
└── merged/
```

Example JSON:

```json
{
  "id": "abc123",
  "pod": "demo",
  "pid": 5678,
  "rootfs": "/path/to/rootfs",
  "command": ["/bin/sh"],
  "created_at": "2026-06-05T00:00:00Z",
  "status": "running"
}
```

## Success checks

```sh
sudo husk run --detach --rootfs ./rootfs sleep 60
sudo husk ps
sudo husk stop <id>
sudo husk rm <id>
```

## What you should learn

A runtime needs bookkeeping: process IDs, mounts, logs, cgroups, and cleanup.

---

# Stage 14: Image import

## Goal

Import a tarball as a named rootfs.

## Target commands

```sh
sudo husk image import alpine-minirootfs.tar.gz alpine
sudo husk run alpine /bin/sh
```

## Tasks

Store images under:

```txt
/var/lib/husk/images/alpine/rootfs/
```

At first, this can simply extract a tarball.

Later, support OCI image layouts and layered images.

## Success checks

```sh
sudo husk image import alpine.tar.gz alpine
sudo husk run alpine cat /etc/os-release
```

## What you should learn

Image handling is separate from runtime isolation. Keep those concerns separate.

---

# Final target

By the end, this should work:

```sh
sudo husk image import alpine.tar.gz alpine
sudo husk pod create web
sudo husk run --detach --pod web alpine python3 -m http.server 8080
sudo husk run --pod web alpine wget -O- http://127.0.0.1:8080
sudo husk pod rm web
```

If both containers can communicate through `127.0.0.1`, you have built the core idea of a pod runtime.

## Recommended implementation order

1. CLI skeleton
2. process execution
3. UTS namespace
4. mount namespace
5. rootfs/chroot
6. PID namespace and `/proc`
7. pause process for pods
8. `setns` into pod namespaces
9. loopback networking
10. bridge/veth networking
11. overlayfs
12. cgroups
13. state/lifecycle
14. image import

## Things to intentionally postpone

Save these for after the core works:

- rootless mode
- user namespaces
- seccomp
- capabilities dropping
- AppArmor/SELinux
- OCI runtime spec compatibility
- OCI registry pull
- shared PID namespace pods
- port publishing
- DNS

## Safety notes

This project uses privileged Linux features. Prefer working in a VM.

Be especially careful with:

- recursive deletes under `/var/lib/husk`
- bind mounts
- overlay mounts
- iptables/nftables rules
- cgroup writes

Never test destructive cleanup logic against user-provided paths without validating them first.
