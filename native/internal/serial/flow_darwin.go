//go:build darwin

package serial

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// applyHardwareFlowControl enables RTS/CTS flow control on the already-open
// library port and verifies the driver retained CRTSCTS. Some drivers (e.g.
// the macOS CH340 driver) silently drop the flag; that is reported as
// ErrFlowControlUnsupported instead of pretending flow control is active.
func applyHardwareFlowControl(p any) error {
	fd, ok := portHandle(p)
	if !ok {
		return fmt.Errorf("%w: cannot access serial handle", ErrFlowControlUnsupported)
	}
	t, err := unix.IoctlGetTermios(fd, unix.TIOCGETA)
	if err != nil {
		return fmt.Errorf("%w: read termios: %v", ErrFlowControlUnsupported, err)
	}
	t.Cflag |= unix.CRTSCTS
	if err := unix.IoctlSetTermios(fd, unix.TIOCSETA, t); err != nil {
		return fmt.Errorf("%w: set CRTSCTS: %v", ErrFlowControlUnsupported, err)
	}
	check, err := unix.IoctlGetTermios(fd, unix.TIOCGETA)
	if err != nil {
		return fmt.Errorf("%w: verify termios: %v", ErrFlowControlUnsupported, err)
	}
	if check.Cflag&unix.CRTSCTS == 0 {
		return fmt.Errorf("%w: driver did not retain CRTSCTS", ErrFlowControlUnsupported)
	}
	return nil
}

// flowControlEnabled reports whether CRTSCTS is set on the port's descriptor.
func flowControlEnabled(p any) (bool, error) {
	fd, ok := portHandle(p)
	if !ok {
		return false, ErrFlowControlUnsupported
	}
	t, err := unix.IoctlGetTermios(fd, unix.TIOCGETA)
	if err != nil {
		return false, err
	}
	return t.Cflag&unix.CRTSCTS != 0, nil
}
