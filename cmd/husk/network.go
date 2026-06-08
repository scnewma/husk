package main

import (
	"os/exec"
	"strconv"
)

func EnsureBridge(name, cidr string) error {
	// check if bridge already exists
	if err := exec.Command("ip", "link", "show", name).Run(); err == nil {
		return runCmd("ip", "link", "set", name, "up")
	}

	return runCmds([][]string{
		{"ip", "link", "add", name, "type", "bridge"},
		{"ip", "addr", "add", cidr, "dev", name},
		{"ip", "link", "set", name, "up"},
	})
}

func CreateVethPair(hostif, podif string) error {
	// cleanup previous runs
	_ = DeleteVeth(hostif)

	return runCmd("ip", "link", "add", hostif, "type", "veth", "peer", "name", podif)
}

func DeleteVeth(hostif string) error {
	return runCmd("ip", "link", "del", hostif)
}

func AttachToBridge(hostif, bridgeName string) error {
	return runCmds([][]string{
		{"ip", "link", "set", hostif, "master", bridgeName},
		{"ip", "link", "set", hostif, "up"},
	})
}

// ConfigurePodif moves the pod side of the veth pair into the network
// namespace of the pod, renames it, assigns an IP address, and brings up
// the interface.
func ConfigurePodif(podif string, pausePID int, addr string, gateway string) error {
	pid := strconv.Itoa(pausePID)
	return runCmds([][]string{
		// move if into ns
		{"ip", "link", "set", podif, "netns", pid},
		// rename to eth0
		{"nsenter", "-t", pid, "-n", "ip", "link", "set", podif, "name", "eth0"},
		// add ip addr
		{"nsenter", "-t", pid, "-n", "ip", "addr", "add", addr, "dev", "eth0"},
		// bring up eth0
		{"nsenter", "-t", pid, "-n", "ip", "link", "set", "eth0", "up"},
		// bring up loopback
		{"nsenter", "-t", pid, "-n", "ip", "link", "set", "lo", "up"},
		// add default route
		{"nsenter", "-t", pid, "-n", "ip", "route", "add", "default", "via", gateway},
	})
}

// these are partial commands that assume they are prefixed with `iptables {-A|-C}`
var (
	masquerade = []string{
		"POSTROUTING", "-t", "nat", "-s", bridgeCIDR, "!", "-o", bridgeName, "-j", "MASQUERADE",
	}
	forwardAccept = []string{
		"FORWARD", "-i", bridgeName, "!", "-o", bridgeName, "-j", "ACCEPT",
	}
	returnConntrack = []string{
		"FORWARD", "-o", bridgeName, "-m", "conntrack", "--ctstate", "RELATED,ESTABLISHED", "-j", "ACCEPT",
	}
)

func SetupMasquerade() error {
	for _, rule := range [][]string{masquerade, forwardAccept, returnConntrack} {
		// check if rule exists already
		if err := runCmd(append([]string{"iptables", "-C"}, rule...)...); err != nil {
			// rule does not exist, so add it
			if err := runCmd(append([]string{"iptables", "-A"}, rule...)...); err != nil {
				return err
			}
		}
	}
	return nil
}

func CleanupMasquerade() error {
	for _, rule := range [][]string{masquerade, forwardAccept, returnConntrack} {
		if err := runCmd(append([]string{"iptables", "-D"}, rule...)...); err != nil {
			return err
		}
	}
	return nil
}
