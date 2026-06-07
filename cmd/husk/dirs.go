package main

import "path/filepath"

var (
	// TODO: Should probably be /var/lib/husk
	StateDir = "./husk-state"

	PodsDir = filepath.Join(StateDir, "pods")
)
