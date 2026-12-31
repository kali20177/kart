//go:build !darwin && !linux

package serial

import "fmt"

func applyHardwareFlowControl(p any) error {
	return fmt.Errorf("%w: not implemented on this platform", ErrFlowControlUnsupported)
}

func flowControlEnabled(p any) (bool, error) {
	return false, fmt.Errorf("%w: not implemented on this platform", ErrFlowControlUnsupported)
}
