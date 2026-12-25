//go:build !windows

package blog

import (
	"io/fs"
	"os/exec"
)

func hidden(fs.FileInfo) bool { return false }
func quiet(*exec.Cmd)         {}
