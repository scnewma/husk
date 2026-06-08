package main

import (
	"fmt"
	"os/exec"
)

func runCmd(args ...string) error {
	c := exec.Command(args[0], args[1:]...)
	if out, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %w\nOutput:\n%s", args, err, string(out))
	}
	return nil
}

// runCmds runs each of the given commands, returning the first error
func runCmds(commands [][]string) error {
	for _, args := range commands {
		if err := runCmd(args[:]...); err != nil {
			return err
		}
	}
	return nil
}
