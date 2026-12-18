//go:build !windows && !croptop_host

package visual

import (
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

func loadORT(path string) (uintptr, error) {
	return purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
}

func modelPath(path string) (unsafe.Pointer, error) {
	p, err := unix.BytePtrFromString(path)
	return unsafe.Pointer(p), err
}
