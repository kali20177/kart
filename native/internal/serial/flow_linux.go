//go:build linux

package serial

import (
	"fmt"

	"golang.org/x/sys/unix"
)

func applyHardwareFlowControl(p any) error {
	fd, ok := portHandle(p)
	if !ok {
		return fmt.Errorf("%w: cannot access serial handle", ErrFlowControlUnsupported)
	}
	t, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return fmt.Errorf("%w: read termios: %v", ErrFlowControlUnsupported, err)
	}
	t.Cflag |= unix.CRTSCTS
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, t); err != nil {
		return fmt.Errorf("%w: set CRTSCTS: %v", ErrFlowControlUnsupported, err)
	}
	check, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return fmt.Errorf("%w: verify termios: %v", ErrFlowControlUnsupported, err)
	}
	if check.Cflag&unix.CRTSCTS == 0 {
		return fmt.Errorf("%w: driver did not retain CRTSCTS", ErrFlowControlUnsupported)
	}
	return nil
}

func flowControlEnabled(p any) (bool, error) {
	fd, ok := portHandle(p)
	if !ok {
		return false, ErrFlowControlUnsupported
	}
	t, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return false, err
	}
	return t.Cflag&unix.CRTSCTS != 0, nil
}
