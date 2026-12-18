package visual

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

func loadORT(path string) (uintptr, error) {
	dll, err := windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32|windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR)
	return uintptr(dll), err
}

func modelPath(path string) (unsafe.Pointer, error) {
	p, err := windows.UTF16PtrFromString(path)
	return unsafe.Pointer(p), err
}
