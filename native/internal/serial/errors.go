package serial

import (
	"context"
	"errors"
	"io"
	"strings"
	"syscall"

	goserial "go.bug.st/serial"
)

// ErrorKind is the user-facing error category. Only lock-class failures are
// KindBusy; permission, missing devices and unplug events keep their own
// kinds so an enumeration probe never turns them into "occupied".
type ErrorKind string

const (
	KindBusy          ErrorKind = "busy"
	KindPermission    ErrorKind = "permission"
	KindNotFound      ErrorKind = "not-found"
	KindDisconnected  ErrorKind = "disconnected"
	KindInvalidConfig ErrorKind = "invalid-config"
	KindInvalidPort   ErrorKind = "invalid-port"
	KindUnsupported   ErrorKind = "unsupported"
	KindClosed        ErrorKind = "closed"
	KindNotConnected  ErrorKind = "not-connected"
	KindAlreadyOpen   ErrorKind = "already-open"
	KindTimeout       ErrorKind = "timeout"
	KindCanceled      ErrorKind = "canceled"
	KindIO            ErrorKind = "io"
)

var (
	// ErrClosed is returned by a port that has been closed locally.
	ErrClosed = errors.New("serial: port closed")
	// ErrNotConnected is returned by a session without an attached port.
	ErrNotConnected = errors.New("serial: not connected")
	// ErrAlreadyOpen is returned when this process already owns the port.
	ErrAlreadyOpen = errors.New("serial: port already open in this process")
	// ErrBreakInProgress is returned when a second Break pulse overlaps.
	ErrBreakInProgress = errors.New("serial: break pulse already in progress")
	// ErrFlowControlUnsupported is returned when the driver/OS cannot apply
	// hardware (RTS/CTS) flow control. It is never silently ignored.
	ErrFlowControlUnsupported = errors.New("serial: hardware flow control not supported")
	// ErrPortMissing is reported by a reconnect attempt when the refreshed
	// port list no longer contains the configured port.
	ErrPortMissing = errors.New("serial: port missing after refresh")
)

// Error is a structured serial error with a stable Kind, operation and path.
type Error struct {
	Kind ErrorKind
	Op   string
	Path string
	Err  error
}

func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString("serial:")
	if e.Op != "" {
		b.WriteByte(' ')
		b.WriteString(e.Op)
	}
	if e.Path != "" {
		b.WriteByte(' ')
		b.WriteString(e.Path)
	}
	if e.Err != nil {
		b.WriteString(": ")
		b.WriteString(e.Err.Error())
	}
	return b.String()
}

func (e *Error) Unwrap() error { return e.Err }

// KindOf returns the structured kind of err. Non-*Error values are classified
// with the same rules used when wrapping platform errors.
func KindOf(err error) ErrorKind {
	if err == nil {
		return ""
	}
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return ClassifyError(err)
}

// ClassifyError maps platform, library, context and sentinel errors to an
// ErrorKind. Only lock-class failures map to KindBusy.
func ClassifyError(err error) ErrorKind {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, ErrClosed):
		return KindClosed
	case errors.Is(err, ErrNotConnected):
		return KindNotConnected
	case errors.Is(err, ErrAlreadyOpen):
		return KindAlreadyOpen
	case errors.Is(err, ErrFlowControlUnsupported):
		return KindUnsupported
	case errors.Is(err, ErrBreakInProgress):
		return KindIO
	case errors.Is(err, ErrPortMissing):
		return KindNotFound
	case errors.Is(err, context.Canceled):
		return KindCanceled
	case errors.Is(err, context.DeadlineExceeded):
		return KindTimeout
	}

	var coded interface{ Code() goserial.PortErrorCode }
	if errors.As(err, &coded) {
		switch coded.Code() {
		case goserial.PortBusy:
			return KindBusy
		case goserial.PortNotFound:
			return KindNotFound
		case goserial.InvalidSerialPort:
			// go.bug.st/serial wraps an inner InvalidSpeed/InvalidParity/
			// InvalidStopBits/InvalidDataBits error inside InvalidSerialPort
			// without exposing the cause. Use the library's stable message
			// phrases to keep user-fixable parameter errors classified as
			// invalid-config instead of invalid-port.
			msg := strings.ToLower(err.Error())
			if containsAny(msg, "speed invalid", "data bits invalid", "parity invalid",
				"stop bits invalid", "timeout value invalid") {
				return KindInvalidConfig
			}
			return KindInvalidPort
		case goserial.PermissionDenied:
			return KindPermission
		case goserial.InvalidSpeed, goserial.InvalidDataBits, goserial.InvalidParity,
			goserial.InvalidStopBits, goserial.InvalidTimeoutValue:
			return KindInvalidConfig
		case goserial.PortClosed:
			return KindDisconnected
		case goserial.FunctionNotImplemented:
			return KindUnsupported
		default:
			return KindIO
		}
	}

	switch {
	case errors.Is(err, syscall.EBUSY), errors.Is(err, syscall.EAGAIN), errors.Is(err, syscall.EWOULDBLOCK):
		return KindBusy
	case errors.Is(err, syscall.EACCES), errors.Is(err, syscall.EPERM):
		return KindPermission
	case errors.Is(err, syscall.ENOENT):
		return KindNotFound
	case errors.Is(err, syscall.EIO), errors.Is(err, syscall.ENXIO), errors.Is(err, syscall.ENODEV),
		errors.Is(err, syscall.EPIPE), errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.ECONNABORTED),
		errors.Is(err, syscall.EHOSTDOWN), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return KindDisconnected
	case errors.Is(err, syscall.ETIMEDOUT):
		return KindTimeout
	}

	// Last resort for untyped driver errors. Only lock-class phrases count
	// as busy; permission and missing-device phrases stay separate.
	msg := strings.ToLower(err.Error())
	switch {
	case containsAny(msg, "port busy", "port is busy", "serial port busy", "resource busy",
		"device busy", "resource in use", "port in use", "port is in use",
		"temporarily unavailable", "port is locked", "locked by", "exclusive access"):
		return KindBusy
	case containsAny(msg, "permission denied", "access is denied", "operation not permitted"):
		return KindPermission
	case containsAny(msg, "no such file", "not found", "does not exist", "cannot find"):
		return KindNotFound
	case containsAny(msg, "port has been closed", "device not configured", "input/output error",
		"i/o error", "broken pipe", "connection reset", "device disconnected", "no such device or address",
		"unplugged", "disconnected"):
		return KindDisconnected
	case containsAny(msg, "inappropriate ioctl", "operation not supported", "not implemented"):
		return KindUnsupported
	case containsAny(msg, "timed out", "timeout"):
		return KindTimeout
	}
	return KindIO
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// wrapError attaches operation/path context while preserving classification.
func wrapError(op, path string, err error) error {
	if err == nil {
		return nil
	}
	if existing, ok := err.(*Error); ok {
		return existing
	}
	return &Error{Kind: ClassifyError(err), Op: op, Path: path, Err: err}
}
