//go:build unix

package config

import (
	"os"
	"syscall"
)

func openFile(path string) (*os.File, error) {
	// If the file was replaced with a FIFO since Stat, don't block in open.
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}
