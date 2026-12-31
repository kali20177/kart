package serial

import (
	"context"
	"errors"
	"fmt"
	"io"
	"syscall"
	"testing"

	goserial "go.bug.st/serial"
)

// fakePortError implements the same Code() shape as go.bug.st/serial.PortError.
type fakePortError struct{ code goserial.PortErrorCode }

func (e fakePortError) Error() string                { return "fake port error" }
func (e fakePortError) Code() goserial.PortErrorCode { return e.code }

func TestClassifyPortErrorCodes(t *testing.T) {
	cases := []struct {
		code goserial.PortErrorCode
		want ErrorKind
	}{
		{goserial.PortBusy, KindBusy},
		{goserial.PortNotFound, KindNotFound},
		{goserial.InvalidSerialPort, KindInvalidPort},
		{goserial.PermissionDenied, KindPermission},
		{goserial.InvalidSpeed, KindInvalidConfig},
		{goserial.InvalidDataBits, KindInvalidConfig},
		{goserial.InvalidParity, KindInvalidConfig},
		{goserial.InvalidStopBits, KindInvalidConfig},
		{goserial.InvalidTimeoutValue, KindInvalidConfig},
		{goserial.ErrorEnumeratingPorts, KindIO},
		{goserial.PortClosed, KindDisconnected},
		{goserial.FunctionNotImplemented, KindUnsupported},
	}
	for _, tc := range cases {
		err := fakePortError{tc.code}
		if got := ClassifyError(err); got != tc.want {
			t.Errorf("ClassifyError(PortError code %d) = %q, want %q", tc.code, got, tc.want)
		}
	}
}

func TestClassifySyscallAndSentinelErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want ErrorKind
	}{
		{"wrapped EBUSY", fmt.Errorf("open: %w", syscall.EBUSY), KindBusy},
		{"wrapped EAGAIN", fmt.Errorf("open: %w", syscall.EAGAIN), KindBusy},
		{"wrapped EACCES", fmt.Errorf("open: %w", syscall.EACCES), KindPermission},
		{"wrapped EPERM", fmt.Errorf("open: %w", syscall.EPERM), KindPermission},
		{"wrapped ENOENT", fmt.Errorf("open: %w", syscall.ENOENT), KindNotFound},
		{"wrapped EIO", fmt.Errorf("read: %w", syscall.EIO), KindDisconnected},
		{"wrapped ENXIO", fmt.Errorf("read: %w", syscall.ENXIO), KindDisconnected},
		{"wrapped ENODEV", fmt.Errorf("read: %w", syscall.ENODEV), KindDisconnected},
		{"wrapped EPIPE", fmt.Errorf("write: %w", syscall.EPIPE), KindDisconnected},
		{"wrapped ECONNRESET", fmt.Errorf("read: %w", syscall.ECONNRESET), KindDisconnected},
		{"EOF", io.EOF, KindDisconnected},
		{"unexpected EOF", io.ErrUnexpectedEOF, KindDisconnected},
		{"ETIMEDOUT", syscall.ETIMEDOUT, KindTimeout},
		{"context canceled", fmt.Errorf("read: %w", context.Canceled), KindCanceled},
		{"context deadline", fmt.Errorf("read: %w", context.DeadlineExceeded), KindTimeout},
		{"ErrClosed", fmt.Errorf("read: %w", ErrClosed), KindClosed},
		{"ErrNotConnected", ErrNotConnected, KindNotConnected},
		{"ErrAlreadyOpen", ErrAlreadyOpen, KindAlreadyOpen},
		{"ErrFlowControlUnsupported", ErrFlowControlUnsupported, KindUnsupported},
		{"ErrBreakInProgress", ErrBreakInProgress, KindIO},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ClassifyError(tc.err); got != tc.want {
				t.Errorf("ClassifyError(%v) = %q, want %q", tc.err, got, tc.want)
			}
		})
	}
}

func TestClassifyStringFallbacksOnlyLockErrorsAreBusy(t *testing.T) {
	cases := []struct {
		msg  string
		want ErrorKind
	}{
		{"Resource busy", KindBusy},
		{"Serial port busy", KindBusy},
		{"Device or resource busy", KindBusy},
		{"port is locked by another process", KindBusy},
		{"Resource temporarily unavailable", KindBusy},
		{"Resource in use", KindBusy},
		{"Permission denied, cannot open /dev/ttyUSB0", KindPermission},
		{"open /dev/cu.x: access is denied", KindPermission},
		{"Cannot open /dev/ttyUSB0: No such file or directory", KindNotFound},
		{"port does not exist", KindNotFound},
		{"device not configured", KindDisconnected},
		{"Port has been closed", KindDisconnected},
		{"Input/output error", KindDisconnected},
		{"broken pipe", KindDisconnected},
		{"inappropriate ioctl for device", KindUnsupported},
		{"operation not supported", KindUnsupported},
		{"some unexpected driver failure", KindIO},
	}
	for _, tc := range cases {
		err := errors.New(tc.msg)
		if got := ClassifyError(err); got != tc.want {
			t.Errorf("ClassifyError(%q) = %q, want %q", tc.msg, got, tc.want)
		}
	}
}

func TestErrorWrappingPreservesKindAndUnwrap(t *testing.T) {
	cause := fmt.Errorf("open: %w", syscall.EACCES)
	err := &Error{Kind: KindPermission, Op: "open", Path: "/dev/cu.demo", Err: cause}
	if KindOf(err) != KindPermission {
		t.Fatalf("KindOf = %q, want permission", KindOf(err))
	}
	if !errors.Is(err, syscall.EACCES) {
		t.Fatalf("errors.Is(err, EACCES) = false; Unwrap not working")
	}
	if got := err.Error(); got == "" {
		t.Fatal("empty Error() string")
	}
	// A wrapped structured error keeps the inner kind and message.
	wrapped := fmt.Errorf("outer: %w", err)
	if KindOf(wrapped) != KindPermission {
		t.Fatalf("KindOf(wrapped) = %q, want permission", KindOf(wrapped))
	}
}

func TestClassifyNil(t *testing.T) {
	if got := ClassifyError(nil); got != "" {
		t.Fatalf("ClassifyError(nil) = %q, want empty", got)
	}
	if got := KindOf(nil); got != "" {
		t.Fatalf("KindOf(nil) = %q, want empty", got)
	}
}
