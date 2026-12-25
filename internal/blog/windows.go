//go:build windows

package blog

import (
	"io/fs"
	"os/exec"
	"syscall"
)

func hidden(i fs.FileInfo) bool {
	a := i.Sys().(*syscall.Win32FileAttributeData).FileAttributes
	return a&(syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM|syscall.FILE_ATTRIBUTE_REPARSE_POINT) != 0
}
func quiet(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }

func reparse(i fs.FileInfo) bool {
	return i.Sys().(*syscall.Win32FileAttributeData).FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
