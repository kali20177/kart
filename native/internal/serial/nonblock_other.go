//go:build !darwin && !linux

package serial

// setNonblocking is a no-op on platforms where blocking write wakeups have
// not been implemented/verified yet (Windows is unverified).
func setNonblocking(p any) error { return nil }
