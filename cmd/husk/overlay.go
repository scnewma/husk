//go:build linux

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

type Overlay struct {
	LowerDir string
	UpperDir string
	WorkDir  string

	// the directory that lower,upper,work are in
	RootDir   string
	MergedDir string
}

func NewOverlay(containerID string, rootfs string) (*Overlay, error) {
	var err error
	rootfs, err = filepath.Abs(rootfs)
	if err != nil {
		return nil, err
	}

	ctrd := filepath.Join(ContainersDir, containerID)

	return &Overlay{
		LowerDir:  rootfs,
		UpperDir:  filepath.Join(ctrd, "upper"),
		WorkDir:   filepath.Join(ctrd, "work"),
		RootDir:   ctrd,
		MergedDir: filepath.Join(ctrd, "merged"),
	}, nil
}

func (o *Overlay) Mount() error {
	for _, d := range []string{o.UpperDir, o.WorkDir, o.MergedDir} {
		if err := os.MkdirAll(d, 0755); err != nil {
			return err
		}
	}

	data := fmt.Sprintf("lowerdir=%s,upperdir=%s,workdir=%s", o.LowerDir, o.UpperDir, o.WorkDir)
	err := unix.Mount("overlay", o.MergedDir, "overlay", 0, data)
	if err != nil {
		return fmt.Errorf("bind mounting rootfs: %w", err)
	}
	return nil
}

func (o *Overlay) Unmount() error {
	if err := unix.Unmount(o.MergedDir, 0); err != nil {
		return err
	}

	return os.RemoveAll(o.RootDir)
}
