//go:build !windows

package blog

import (
	"io/fs"
	"os/exec"
)

func hidden(fs.FileInfo) bool { return false }
func quiet(*exec.Cmd)         {}

func reparse(i fs.FileInfo) bool { return i.Mode()&fs.ModeSymlink != 0 }
