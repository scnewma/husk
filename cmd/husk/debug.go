package main

import "os"

func DebugEnabled() bool {
	return os.Getenv("HUSK_DEBUG") == "1"
}
