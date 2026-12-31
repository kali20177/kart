//go:build !darwin && !linux

package serial

// isWouldBlock is false on platforms whose non-blocking write path is not
// implemented yet; blocking writes remain in use there.
func isWouldBlock(err error) bool { return false }
