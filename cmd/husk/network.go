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

	commands := [][]string{
		{"ip", "link", "add", name, "type", "bridge"},
		{"ip", "addr", "add", cidr, "dev", name},
		{"ip", "link", "set", name, "up"},
	}

	for _, args := range commands {
		if err := runCmd(args[0], args[1:]...); err != nil {
			return err
		}
	}

	return nil
}

func BringUpLoopbackIf(pid int) error {
	nsenter := exec.Command("nsenter", "-t", strconv.Itoa(pid), "-n", "ip", "link", "set", "lo", "up")
	if err := nsenter.Run(); err != nil {
		return fmt.Errorf("bringing up loopback: %w", err)
	}
	return nil
}
