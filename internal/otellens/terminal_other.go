//go:build !linux && !darwin

package otellens

import "os"

func fileIsTerminal(*os.File) bool { return false }
