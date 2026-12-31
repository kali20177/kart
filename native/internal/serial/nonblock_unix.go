//go:build darwin || linux

package serial

import (
	"errors"

	"golang.org/x/sys/unix"
)

// setNonblocking flips the serial fd to O_NONBLOCK after open. This makes
// library writes return partial counts/EAGAIN instead of blocking the writer
// goroutine inside the kernel, so closed/context-canceled writes can be woken.
// The library's Read uses select(2) before read(2), which still works on a
// non-blocking descriptor (EAGAIN is treated as spurious and retried).
func setNonblocking(p any) error {
	fd, ok := portHandle(p)
	if !ok {
		return errors.New("serial: cannot access port handle for non-blocking I/O")
	}
	return unix.SetNonblock(fd, true)
}
