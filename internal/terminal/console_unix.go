//go:build darwin || linux

package terminal

import "os"

func prepare(out *os.File) (bool, func()) { return IsTerminal(out), func() {} }
