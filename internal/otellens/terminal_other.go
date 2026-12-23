//go:build !linux

package otellens

import "os"

func fileIsTerminal(*os.File) bool { return false }
