//go:build darwin || linux

package serial

import (
	"reflect"
	"unsafe"
)

// portHandle extracts the unexported file descriptor from the go.bug.st/serial
// port (module version pinned to v1.7.1 in go.mod). The library offers no
// public flow-control API, so hardware flow control is applied by toggling
// CRTSCTS on this same descriptor after open. The helper also follows an
// embedded "Port" interface field so it works for *realRawPort wrappers.
func portHandle(p any) (int, bool) {
	if p == nil {
		return 0, false
	}
	v := reflect.ValueOf(p)
	for v.IsValid() && v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return 0, false
		}
		elem := v.Elem()
		if elem.Kind() != reflect.Struct {
			return 0, false
		}
		if f := elem.FieldByName("handle"); f.IsValid() {
			if f.Kind() != reflect.Int && f.Kind() != reflect.Int32 && f.Kind() != reflect.Int64 &&
				f.Kind() != reflect.Uint && f.Kind() != reflect.Uint32 && f.Kind() != reflect.Uint64 && f.Kind() != reflect.Uintptr {
				return 0, false
			}
			readable := reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem()
			if readable.Kind() == reflect.Int || readable.Kind() == reflect.Int32 || readable.Kind() == reflect.Int64 {
				return int(readable.Int()), true
			}
			return int(readable.Uint()), true
		}
		if f := elem.FieldByName("Port"); f.IsValid() && f.Kind() == reflect.Interface {
			if f.IsNil() {
				return 0, false
			}
			readable := reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem()
			v = readable.Elem()
			continue
		}
		return 0, false
	}
	return 0, false
}
