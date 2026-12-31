//go:build darwin || linux

package serial

import (
	"context"
	"errors"
	"io"
	"syscall"

	"golang.org/x/sys/unix"
)

func isWouldBlock(err error) bool {
	return errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.EWOULDBLOCK)
}

// writeContext writes data on the non-blocking fd, polling for POLLOUT in
// short slices while honoring ctx cancellation and port close.
func (r *realRawPort) writeContext(ctx context.Context, data []byte, closed <-chan struct{}) (int, error) {
	fd, hasFD := portHandle(r)
	total := 0
	for total < len(data) {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		select {
		case <-closed:
			return total, ErrClosed
		default:
		}
		n, err := r.Port.Write(data[total:])
		if n > 0 {
			total += n
		}
		if err == nil {
			if n == 0 {
				return total, io.ErrShortWrite
			}
			continue
		}
		if !isWouldBlock(err) {
			return total, err
		}
		if !hasFD {
			return total, err
		}
		pfd := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLOUT}}
		for {
			if err := ctx.Err(); err != nil {
				return total, err
			}
			select {
			case <-closed:
				return total, ErrClosed
			default:
			}
			n, perr := unix.Poll(pfd, 50) // bounded slice so cancel/close is noticed
			if perr != nil {
				if errors.Is(perr, syscall.EINTR) {
					continue
				}
				return total, perr
			}
			if n > 0 {
				if pfd[0].Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 {
					return total, syscall.EIO
				}
				break
			}
		}
	}
	return total, nil
}
