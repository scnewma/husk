package main

import (
	"fmt"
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
	_ = runCmd("ip", "link", "del", hostif)

	return runCmd("ip", "link", "add", hostif, "type", "veth", "peer", "name", podif)
}

func AttachToBridge(hostif, bridgeName string) error {
	return runCmds([][]string{
		{"ip", "link", "set", hostif, "master", bridgeName},
		{"ip", "link", "set", hostif, "up"},
	})
}

func BringUpLoopbackIf(pid int) error {
	nsenter := exec.Command("nsenter", "-t", strconv.Itoa(pid), "-n", "ip", "link", "set", "lo", "up")
	if err := nsenter.Run(); err != nil {
		return fmt.Errorf("bringing up loopback: %w", err)
	}
	return nil
}
