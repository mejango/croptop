package visual

import (
	"errors"

	"runtime"
	"slices"
	"unsafe"
)

// Only the CPU, single-input/single-output subset used by our pinned models.
// OrtApi field offsets follow the append-only C ABI in Microsoft's
// v1.23.2/include/onnxruntime/core/session/onnxruntime_c_api.h.
type ort struct {
	env, mem                                                                    uintptr
	message                                                                     func(uintptr) string
	freeStatus, freeEnv, freeMem, freeSession, freeOptions, freeValue, freeInfo func(uintptr)
	createOptions                                                               func(*uintptr) uintptr
	threads                                                                     func(uintptr, int32) uintptr
	createSession                                                               func(uintptr, unsafe.Pointer, uintptr, *uintptr) uintptr
	tensor                                                                      func(uintptr, unsafe.Pointer, uintptr, *int64, uintptr, int32, *uintptr) uintptr
	runModel                                                                    func(uintptr, uintptr, **byte, *uintptr, uintptr, **byte, uintptr, *uintptr) uintptr
	info                                                                        func(uintptr, *uintptr) uintptr
	element                                                                     func(uintptr, *int32) uintptr
	rank                                                                        func(uintptr, *uintptr) uintptr
	dims                                                                        func(uintptr, *int64, uintptr) uintptr
	data                                                                        func(uintptr, **float32) uintptr
}

func (o *ort) check(status uintptr) error {
	if status == 0 {
		return nil
	}
	defer o.freeStatus(status)
	return errors.New(o.message(status))
}

type session struct {
	*ort
	handle uintptr
}

func (o *ort) session(path string) (*session, error) {
	p, err := modelPath(path)
	if err != nil {
		return nil, err
	}
	var opts uintptr
	if err := o.check(o.createOptions(&opts)); err != nil {
		return nil, err
	}
	defer o.freeOptions(opts)
	if err := o.check(o.threads(opts, 2)); err != nil {
		return nil, err
	}
	s := &session{ort: o}
	if err := o.check(o.createSession(o.env, p, opts, &s.handle)); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *session) close() {
	if s != nil && s.handle != 0 {
		s.freeSession(s.handle)
		s.handle = 0
	}
}

func (s *session) run(input, output string, shape []int64, data []float32) ([]float32, []int64, error) {
	return runTensor(s, input, output, shape, data, 1)
}

func size(shape []int64) int {
	n := 1
	for _, d := range shape {
		if d <= 0 || d > (1<<26)/int64(n) {
			return 0
		}
		n *= int(d)
	}
	return n
}

func runTensor[T int64 | float32](s *session, input, output string, shape []int64, data []T, kind int32) ([]float32, []int64, error) {
	if len(shape) == 0 || len(data) == 0 || size(shape) != len(data) {
		return nil, nil, errors.New("invalid input shape")
	}
	var x, y, info uintptr
	var pin runtime.Pinner
	pin.Pin(&data[0])
	defer pin.Unpin()
	if err := s.check(s.tensor(s.mem, unsafe.Pointer(&data[0]), uintptr(len(data))*unsafe.Sizeof(data[0]), &shape[0], uintptr(len(shape)), kind, &x)); err != nil {
		return nil, nil, err
	}
	defer s.freeValue(x)
	in, out := &[]byte(input + "\x00")[0], &[]byte(output + "\x00")[0]
	if err := s.check(s.runModel(s.handle, 0, &in, &x, 1, &out, 1, &y)); err != nil {
		return nil, nil, err
	}
	defer s.freeValue(y)
	if err := s.check(s.info(y, &info)); err != nil {
		return nil, nil, err
	}
	defer s.freeInfo(info)
	var rank uintptr
	var typ int32
	if err := s.check(s.element(info, &typ)); err != nil {
		return nil, nil, err
	}
	if err := s.check(s.rank(info, &rank)); err != nil {
		return nil, nil, err
	}
	if rank < 1 || rank > 8 || typ != 1 {
		return nil, nil, errors.New("unsupported output tensor")
	}
	dims := make([]int64, rank)
	if err := s.check(s.dims(info, &dims[0], rank)); err != nil {
		return nil, nil, err
	}
	var ptr *float32
	if err := s.check(s.data(y, &ptr)); err != nil {
		return nil, nil, err
	}
	n := size(dims)
	if ptr == nil || n == 0 {
		return nil, nil, errors.New("invalid output shape")
	}
	return slices.Clone(unsafe.Slice(ptr, n)), dims, nil
}
