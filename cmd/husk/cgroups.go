package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

func EnsureParentCgroup(path string) error {
	// ensure cgroup exists
	_, err := os.Stat(path)
	if os.IsNotExist(err) {
		// create it
		if err := os.Mkdir(path, 0755); err != nil {
			return err
		}
	} else if err != nil {
		return fmt.Errorf("stat %s: %w", path, err)
	}

	// TODO: Should probably check before just
	// overwriting.
	// update subtree_control
	return writeControl(filepath.Join(path, "cgroup.subtree_control"), "+memory +cpu")
}

type Cgroups struct {
	Path string
}

func CreateCgroups(containerID string, mem string, cpus int) (*Cgroups, error) {
	huskcg := "/sys/fs/cgroup/husk"
	if err := EnsureParentCgroup(huskcg); err != nil {
		return nil, err
	}

	// create container group
	ctrcg := filepath.Join(huskcg, containerID)
	if err := os.MkdirAll(ctrcg, 0755); err != nil {
		return nil, fmt.Errorf("creating cgroup: %w", err)
	}

	cgroup := &Cgroups{ctrcg}
	var err error
	if mem != "" {
		err = errors.Join(err, cgroup.SetMem(mem))
	}
	if cpus > 0 {
		err = errors.Join(err, cgroup.SetCPUs(cpus))
	}
	return cgroup, err
}

func (g *Cgroups) Remove() error {
	return os.RemoveAll(g.Path)
}

var memoryRe = regexp.MustCompile(`^([0-9]+)([KkMm]?)$`)

func (g *Cgroups) SetMem(mem string) error {
	m := memoryRe.FindStringSubmatch(mem)
	if m == nil {
		return fmt.Errorf("invalid memory value %q; use bytes, K, or M", mem)
	}

	n, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return err
	}

	switch strings.ToUpper(m[2]) {
	case "":
		// fallthrough
	case "K":
		n *= 1024
	case "M":
		n *= 1024 * 1024
	default:
		return fmt.Errorf("invalid memory unit %q", m[2])
	}

	return g.update("memory.max", strconv.FormatInt(n, 10))
}

func (g *Cgroups) SetCPUs(cpus int) error {
	v := fmt.Sprintf("%d 100000", cpus*100000)
	return g.update("cpu.max", v)
}

// overwrites pid for now bc we assume one container per cgroup
func (g *Cgroups) AddProc(pid int) error {
	return g.update("cgroup.procs", strconv.Itoa(pid))
}

func (g *Cgroups) update(name string, value string) error {
	path := filepath.Join(g.Path, name)
	return writeControl(path, value)
}

func writeControl(path, value string) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(value)
	return err
}
