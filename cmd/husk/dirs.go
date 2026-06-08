package main

import (
	"fmt"
	"os"
	"path/filepath"
)

var (
	StateDir      = "<unitialized>"
	PodsDir       = "<unitialized>"
	ContainersDir = "<unitialized>"
)

func init() {
	// TODO: Should probably be /var/lib/husk
	wd, err := os.Getwd()
	if err != nil {
		panic(fmt.Sprintf("could not get working directory: %v", err))
	}

	StateDir = filepath.Join(wd, "husk-state")
	PodsDir = filepath.Join(StateDir, "pods")
	ContainersDir = filepath.Join(StateDir, "containers")
}
