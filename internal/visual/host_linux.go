//go:build croptop_host

package visual

import (
	"errors"
	"unsafe"
)

// Alpine hosts never index desktop images. Keep their Go binary static.
var errHost = errors.New("desktop image analysis unavailable on hosted services")

func (*ort) init(string) error                 { return errHost }
func modelPath(string) (unsafe.Pointer, error) { return nil, errHost }
