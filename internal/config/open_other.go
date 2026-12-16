//go:build !unix

package config

import "os"

func openFile(path string) (*os.File, error) {
	return os.Open(path)
}
