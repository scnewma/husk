package main

import (
	"fmt"
	"os/exec"
)

func runCmd(name string, args ...string) error {
	c := exec.Command(name, args...)
	if out, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("%s %v: %w\nOutput:\n%s", name, args, err, string(out))
	}
	return nil
}

// runCmds runs each of the given commands, returning the first error
func runCmds(commands [][]string) error {
	for _, args := range commands {
		if err := runCmd(args[0], args[1:]...); err != nil {
			return err
		}
	}
	return nil
}
