//go:build darwin

package serial

import (
	"fmt"

	"golang.org/x/sys/unix"
)

type termiosSummary struct {
	DataBits int
	StopBits int
	Parity   string
}

func termiosSummaryForTest(p *port) (termiosSummary, error) {
	fd, ok := portHandle(p.raw)
	if !ok {
		return termiosSummary{}, fmt.Errorf("no handle")
	}
	t, err := unix.IoctlGetTermios(fd, unix.TIOCGETA)
	if err != nil {
		return termiosSummary{}, err
	}
	var sum termiosSummary
	switch t.Cflag & unix.CSIZE {
	case unix.CS5:
		sum.DataBits = 5
	case unix.CS6:
		sum.DataBits = 6
	case unix.CS7:
		sum.DataBits = 7
	case unix.CS8:
		sum.DataBits = 8
	}
	if t.Cflag&unix.CSTOPB != 0 {
		sum.StopBits = 2
	} else {
		sum.StopBits = 1
	}
	switch {
	case t.Cflag&unix.PARENB == 0:
		sum.Parity = "none"
	case t.Cflag&unix.PARODD != 0:
		sum.Parity = "odd"
	default:
		sum.Parity = "even"
	}
	return sum, nil
}
