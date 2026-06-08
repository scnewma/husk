# husk

A "container" runtime optimized for learning. Supports running multiple
isolated processes in a "pod" (shared network, ipc, host namespaces).

> [!IMPORTANT]
> This is purely a learning project for me, do not use for anything serious.

<details>
<summary>How was this built?</summary>

In order to have a rough guide for this project, I chose to have ChatGPT
generate me a "Build your own X" guide. I didn't follow it to the instruction,
but it was a good resource to have a direction to move towards. This is
committed in [LAB.md](./LAB.md) if you want to try it yourself.
</details>

## Usage

### Requirements

> [!NOTE] No promise that this is a complete list. `husk` shells out to
> binaries to do the network creation.

#### IP Forwarding Enabled

This is required for the containers to access the internet.

```txt
sysctl -w net.ipv4.ip_forward=1
```

#### Download a RootFS

There is [./scripts/download-rootfs.sh](./scripts/download-rootfs.sh) to
download the alpine minirootfs. It also injects `/etc/resolv.conf` with a
public DNS resolver.

### Commands

**Create a Pod**

This creates the Pod structure to be able to run containers inside. This
creates the network, ipc, and uts namespaces, attached to a "pause" process to
keep them alive. It also configures NAT and iptables forwarding/masquerading to
allow communication with the host and the internet.

```sh
sudo husk pod create <pod-name>
```

**Run a Container in the Pod**

This runs a container with the given rootfs in the pod. It shares the
network, ipc, and uts namespaces with the other containers in the pod, but
has it's own mount and pid namespaces. You can provide `--memory` or `--cpus`
to set resource constraints with cgroups. The rootfs is writable in the
container via an overlayfs that doesn't affect the rootfs (destroyed upon
command completion).

```sh
sudo husk pod run --pod <pod-name> --rootfs <path/to/rootfs> [--memory MEMORY] [--cpus CPUS] -- <command>
```

**Delete Pod**

Kills the pause process to free the namespaces. Remove NAT configuration.

> [!NOTE] This does not currently clean up other containers running in the pod
> since `husk` doesn't support detatched containers.

```sh
sudo husk pod delete <pod-name>
```
