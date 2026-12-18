//go:build !croptop_host

package visual

import (
	"errors"
	"github.com/ebitengine/purego"
	"path/filepath"
)

func (o *ort) init(library string) error {
	if !filepath.IsAbs(library) {
		return errors.New("absolute ONNX Runtime path required")
	}
	// Keep native code mapped for the life of the process, including ORT's thread-local destructors.
	h, err := loadORT(library)
	if err != nil {
		return err
	}
	var base func() *uintptr
	purego.RegisterLibFunc(&base, h, "OrtGetApiBase")
	var getAPI func(uint32) *[101]uintptr
	purego.RegisterFunc(&getAPI, *base())
	api := getAPI(23)
	if api == nil {
		return errors.New("ONNX Runtime API 23 required")
	}
	var env func(int32, string, *uintptr) uintptr
	var telemetryOff func(uintptr) uintptr
	var mem func(int32, int32, *uintptr) uintptr
	purego.RegisterFunc(&o.message, api[2])
	purego.RegisterFunc(&env, api[3])
	purego.RegisterFunc(&telemetryOff, api[6])
	purego.RegisterFunc(&o.createSession, api[7])
	purego.RegisterFunc(&o.runModel, api[9])
	purego.RegisterFunc(&o.createOptions, api[10])
	purego.RegisterFunc(&o.threads, api[24])
	purego.RegisterFunc(&o.tensor, api[49])
	purego.RegisterFunc(&o.data, api[51])
	purego.RegisterFunc(&o.element, api[60])
	purego.RegisterFunc(&o.rank, api[61])
	purego.RegisterFunc(&o.dims, api[62])
	purego.RegisterFunc(&o.info, api[65])
	purego.RegisterFunc(&mem, api[69])
	purego.RegisterFunc(&o.freeEnv, api[92])
	purego.RegisterFunc(&o.freeStatus, api[93])
	purego.RegisterFunc(&o.freeMem, api[94])
	purego.RegisterFunc(&o.freeSession, api[95])
	purego.RegisterFunc(&o.freeValue, api[96])
	purego.RegisterFunc(&o.freeInfo, api[99])
	purego.RegisterFunc(&o.freeOptions, api[100])
	if err := o.check(env(3, "croptop", &o.env)); err != nil {
		return err
	}
	if err := o.check(telemetryOff(o.env)); err != nil {
		return err
	}
	return o.check(mem(1, 0, &o.mem))
}
