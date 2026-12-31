// Command proto-serial is the ticket-05 serial prototype and measurement
// tool. It exercises the same internal/serial package the app will use:
// enumeration + occupancy snapshots, parameter matrix on real hardware,
// DTR/RTS/Break, echo round trips, auto-reconnect observation and a
// self-contained virtual PTY reconnect harness.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/kali20177/kart/native/internal/serial"
)

func usage() {
	fmt.Fprintln(os.Stderr, `usage: proto-serial <command> [flags] [args]

commands:
  list       enumerate ports with occupancy/access snapshot (--json)
  probe      open a port with given parameters and optionally write (--write, --modem)
  echo       open, write --payload, read it back and compare (loopback/PTY peer)
  signals    open through a Session and apply --dtr/--rts, optionally --modem
  break      send one Break pulse and report its elapsed duration
  hold       hold a port open for --seconds (for cross-process busy tests)
  matrix     try the parameter matrix against a real port
  reconnect  keep a Session with auto-reconnect on, print events (manual unplug test)
  vpty       self-contained virtual PTY round-trip/disconnect/reconnect measurement`)
}

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return 2
	}
	switch args[0] {
	case "list":
		return runList(args[1:])
	case "probe":
		return runProbe(args[1:])
	case "echo":
		return runEcho(args[1:])
	case "signals":
		return runSignals(args[1:])
	case "break":
		return runBreak(args[1:])
	case "hold":
		return runHold(args[1:])
	case "matrix":
		return runMatrix(args[1:])
	case "reconnect":
		return runReconnect(args[1:])
	case "vpty":
		return runVPTY(args[1:])
	case "-h", "--help", "help":
		usage()
		return 0
	default:
		fmt.Fprintf(os.Stderr, "proto-serial: unknown command %q\n", args[0])
		usage()
		return 2
	}
}

type configFlags struct {
	baud     int
	dataBits int
	stopBits string
	parity   string
	flow     string
}

func addConfigFlags(fs *flag.FlagSet, cf *configFlags) {
	fs.IntVar(&cf.baud, "baud", 115200, "baud rate (1..10000000, custom allowed)")
	fs.IntVar(&cf.dataBits, "data-bits", 8, "data bits (5..8)")
	fs.StringVar(&cf.stopBits, "stop-bits", "1", "stop bits (1, 1.5, 2)")
	fs.StringVar(&cf.parity, "parity", "none", "parity (none, odd, even, mark, space)")
	fs.StringVar(&cf.flow, "flow", "none", "flow control (none, hardware)")
}

func (cf configFlags) config() (serial.Config, error) {
	parity, err := serial.ParseParity(cf.parity)
	if err != nil {
		return serial.Config{}, err
	}
	stop, err := serial.ParseStopBits(cf.stopBits)
	if err != nil {
		return serial.Config{}, err
	}
	flow, err := serial.ParseFlowControl(cf.flow)
	if err != nil {
		return serial.Config{}, err
	}
	cfg := serial.Config{
		BaudRate: cf.baud, DataBits: cf.dataBits, StopBits: stop, Parity: parity, FlowControl: flow,
	}
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func parseOnOff(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "on", "true", "1", "yes":
		return true, nil
	case "off", "false", "0", "no":
		return false, nil
	default:
		return false, fmt.Errorf("want on|off, got %q", s)
	}
}

func errInfo(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf("kind=%s err=%v", serial.KindOf(err), err)
}

type jsonPort struct {
	Path         string            `json:"path"`
	Status       serial.PortStatus `json:"status"`
	Busy         bool              `json:"busy"`
	Selectable   bool              `json:"selectable"`
	Manufacturer string            `json:"manufacturer,omitempty"`
	Product      string            `json:"product,omitempty"`
	SerialNumber string            `json:"serialNumber,omitempty"`
	VID          string            `json:"vendorId,omitempty"`
	PID          string            `json:"productId,omitempty"`
}

func runList(args []string) int {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	mgr := serial.NewManager()
	start := time.Now()
	ports, err := mgr.Enumerate(context.Background())
	elapsed := time.Since(start)
	if err != nil {
		fmt.Printf("LIST error %s elapsed=%s\n", errInfo(err), elapsed.Round(time.Microsecond))
		return 1
	}
	if *asJSON {
		out := make([]jsonPort, 0, len(ports))
		for _, p := range ports {
			out = append(out, jsonPort{
				Path: p.Path, Status: p.Status, Busy: p.Busy, Selectable: p.Selectable(),
				Manufacturer: p.Manufacturer, Product: p.Product, SerialNumber: p.SerialNumber,
				VID: p.VID, PID: p.PID,
			})
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(out)
		fmt.Fprintf(os.Stderr, "# enumerated %d port(s) in %s\n", len(ports), elapsed.Round(time.Microsecond))
		return 0
	}
	fmt.Printf("%-28s %-18s %-5s %s\n", "PORT", "STATUS", "BUSY", "DETAIL")
	for _, p := range ports {
		detail := p.Product
		if p.Manufacturer != "" && detail != "" {
			detail = p.Manufacturer + " " + detail
		} else if detail == "" {
			detail = p.Manufacturer
		}
		if p.VID != "" || p.PID != "" {
			detail = strings.TrimSpace(detail + fmt.Sprintf(" [%s:%s]", p.VID, p.PID))
		}
		fmt.Printf("%-28s %-18s %-5v %s\n", p.Path, p.Status, p.Busy, detail)
	}
	fmt.Printf("# enumerated %d port(s) in %s\n", len(ports), elapsed.Round(time.Microsecond))
	return 0
}

func runProbe(args []string) int {
	fs := flag.NewFlagSet("probe", flag.ContinueOnError)
	var cf configFlags
	addConfigFlags(fs, &cf)
	write := fs.String("write", "", "optional text to write after opening")
	modem := fs.Bool("modem", false, "print modem input bits after opening")
	timeout := fs.Duration("timeout", 3*time.Second, "timeout for connect/write/modem operations")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: proto-serial probe [flags] <path>")
		return 2
	}
	path := fs.Arg(0)
	cfg, err := cf.config()
	if err != nil {
		fmt.Printf("PROBE config error %s\n", errInfo(err))
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	mgr := serial.NewManager()
	start := time.Now()
	port, err := mgr.Open(ctx, path, cfg)
	if err != nil {
		fmt.Printf("OPEN error path=%s %s elapsed=%s\n", path, errInfo(err), time.Since(start).Round(time.Microsecond))
		return 1
	}
	fmt.Printf("OPEN ok path=%s baud=%d data=%d stop=%s parity=%s flow=%s elapsed=%s\n",
		path, cfg.BaudRate, cfg.DataBits, cfg.StopBits, cfg.Parity, cfg.FlowControl,
		time.Since(start).Round(time.Microsecond))
	code := 0
	if *modem {
		ms, merr := port.ModemStatus(ctx)
		if merr != nil {
			fmt.Printf("MODEM error %s\n", errInfo(merr))
			code = 1
		} else {
			fmt.Printf("MODEM cts=%v dsr=%v dcd=%v ri=%v\n", ms.CTS, ms.DSR, ms.DCD, ms.RI)
		}
	}
	if *write != "" {
		wstart := time.Now()
		n, werr := port.Write(ctx, []byte(*write))
		if werr != nil {
			fmt.Printf("WRITE error n=%d %s elapsed=%s\n", n, errInfo(werr), time.Since(wstart).Round(time.Microsecond))
			code = 1
		} else {
			fmt.Printf("WRITE ok n=%d elapsed=%s\n", n, time.Since(wstart).Round(time.Microsecond))
		}
	}
	cstart := time.Now()
	if cerr := port.Close(); cerr != nil {
		fmt.Printf("CLOSE error %s elapsed=%s\n", errInfo(cerr), time.Since(cstart).Round(time.Microsecond))
		code = 1
	} else {
		fmt.Printf("CLOSE ok elapsed=%s\n", time.Since(cstart).Round(time.Microsecond))
	}
	return code
}

func readFullWithTimeout(f *os.File, want int, timeout time.Duration) ([]byte, error) {
	type result struct {
		data []byte
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		buf := make([]byte, want)
		total := 0
		for total < want {
			n, err := f.Read(buf[total:])
			total += n
			if err != nil {
				ch <- result{data: buf[:total], err: err}
				return
			}
			if n == 0 {
				break
			}
		}
		ch <- result{data: buf[:total], err: nil}
	}()
	select {
	case r := <-ch:
		return r.data, r.err
	case <-time.After(timeout):
		return nil, errors.New("timed out waiting for peer bytes")
	}
}

func runEcho(args []string) int {
	fs := flag.NewFlagSet("echo", flag.ContinueOnError)
	var cf configFlags
	addConfigFlags(fs, &cf)
	payload := fs.String("payload", "KART-ECHO", "text to send and expect back")
	timeout := fs.Duration("timeout", time.Second, "read timeout")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: proto-serial echo [flags] <path>")
		return 2
	}
	path := fs.Arg(0)
	cfg, err := cf.config()
	if err != nil {
		fmt.Printf("ECHO config error %s\n", errInfo(err))
		return 2
	}
	mgr := serial.NewManager()
	port, err := mgr.Open(context.Background(), path, cfg)
	if err != nil {
		fmt.Printf("ECHO open error %s\n", errInfo(err))
		return 1
	}
	defer port.Close()
	if _, err := port.Write(context.Background(), []byte(*payload)); err != nil {
		fmt.Printf("ECHO write error %s\n", errInfo(err))
		return 1
	}
	want := len(*payload)
	buf := make([]byte, want)
	total := 0
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	var readErr error
	for total < want {
		n, e := port.Read(ctx, buf[total:])
		total += n
		if e != nil {
			readErr = e
			break
		}
	}
	if readErr != nil {
		fmt.Printf("ECHO read error after=%d %s\n", total, errInfo(readErr))
		return 1
	}
	got := string(buf[:total])
	match := got == *payload
	fmt.Printf("ECHO read=%q want=%q match=%v\n", got, *payload, match)
	if !match {
		return 1
	}
	return 0
}

func runSignals(args []string) int {
	fs := flag.NewFlagSet("signals", flag.ContinueOnError)
	var cf configFlags
	addConfigFlags(fs, &cf)
	dtr := fs.String("dtr", "", "set DTR (on|off); omit to leave intent unchanged")
	rts := fs.String("rts", "", "set RTS (on|off); omit to leave intent unchanged")
	modem := fs.Bool("modem", false, "read and print modem input bits")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: proto-serial signals [flags] <path>")
		return 2
	}
	path := fs.Arg(0)
	cfg, err := cf.config()
	if err != nil {
		fmt.Printf("SIGNALS config error %s\n", errInfo(err))
		return 2
	}
	var dtrSet, rtsSet bool
	var dtrVal, rtsVal bool
	if *dtr != "" {
		dtrVal, err = parseOnOff(*dtr)
		if err != nil {
			fmt.Fprintf(os.Stderr, "bad --dtr: %v\n", err)
			return 2
		}
		dtrSet = true
	}
	if *rts != "" {
		rtsVal, err = parseOnOff(*rts)
		if err != nil {
			fmt.Fprintf(os.Stderr, "bad --rts: %v\n", err)
			return 2
		}
		rtsSet = true
	}
	mgr := serial.NewManager()
	sess, err := serial.NewSession(serial.SessionOptions{Path: path, Config: cfg, Connector: mgr})
	if err != nil {
		fmt.Printf("SIGNALS session error %s\n", errInfo(err))
		return 2
	}
	ctx := context.Background()
	if err := sess.Connect(ctx); err != nil {
		fmt.Printf("OPEN error %s\n", errInfo(err))
		return 1
	}
	fmt.Println("OPEN ok")
	code := 0
	if dtrSet {
		if err := sess.SetDTR(ctx, dtrVal); err != nil {
			fmt.Printf("DTR set=%v error %s\n", dtrVal, errInfo(err))
			code = 1
		} else {
			fmt.Printf("DTR set=%v ok\n", dtrVal)
		}
	}
	if rtsSet {
		if err := sess.SetRTS(ctx, rtsVal); err != nil {
			fmt.Printf("RTS set=%v error %s\n", rtsVal, errInfo(err))
			code = 1
		} else {
			fmt.Printf("RTS set=%v ok\n", rtsVal)
		}
	}
	fmt.Printf("DESIRED dtr=%v rts=%v\n", sess.DesiredSignals().DTR, sess.DesiredSignals().RTS)
	if *modem {
		ms, merr := sess.ModemStatus(ctx)
		if merr != nil {
			fmt.Printf("MODEM error %s\n", errInfo(merr))
			code = 1
		} else {
			fmt.Printf("MODEM cts=%v dsr=%v dcd=%v ri=%v\n", ms.CTS, ms.DSR, ms.DCD, ms.RI)
		}
	}
	if derr := sess.Disconnect(ctx); derr != nil {
		fmt.Printf("CLOSE error %s\n", errInfo(derr))
		code = 1
	} else {
		fmt.Println("CLOSE ok")
	}
	return code
}

func runBreak(args []string) int {
	fs := flag.NewFlagSet("break", flag.ContinueOnError)
	var cf configFlags
	addConfigFlags(fs, &cf)
	timeout := fs.Duration("timeout", 2*time.Second, "timeout for the break pulse")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: proto-serial break [flags] <path>")
		return 2
	}
	path := fs.Arg(0)
	cfg, err := cf.config()
	if err != nil {
		fmt.Printf("BREAK config error %s\n", errInfo(err))
		return 2
	}
	mgr := serial.NewManager()
	sess, err := serial.NewSession(serial.SessionOptions{Path: path, Config: cfg, Connector: mgr})
	if err != nil {
		fmt.Printf("BREAK session error %s\n", errInfo(err))
		return 2
	}
	ctx := context.Background()
	if err := sess.Connect(ctx); err != nil {
		fmt.Printf("OPEN error %s\n", errInfo(err))
		return 1
	}
	defer sess.Disconnect(ctx)
	start := time.Now()
	bctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	err = sess.BreakPulse(bctx)
	elapsed := time.Since(start)
	if err != nil {
		fmt.Printf("BREAK error %s elapsed=%s\n", errInfo(err), elapsed.Round(time.Microsecond))
		return 1
	}
	fmt.Printf("BREAK ok elapsed=%s want=%s\n", elapsed.Round(time.Microsecond), serial.BreakPulseDuration)
	return 0
}

func runHold(args []string) int {
	fs := flag.NewFlagSet("hold", flag.ContinueOnError)
	var cf configFlags
	addConfigFlags(fs, &cf)
	seconds := fs.Float64("seconds", 3, "how long to hold the port open")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: proto-serial hold [flags] <path>")
		return 2
	}
	path := fs.Arg(0)
	cfg, err := cf.config()
	if err != nil {
		fmt.Printf("HOLD config error %s\n", errInfo(err))
		return 2
	}
	mgr := serial.NewManager()
	port, err := mgr.Open(context.Background(), path, cfg)
	if err != nil {
		fmt.Printf("HOLD open error %s\n", errInfo(err))
		return 1
	}
	fmt.Printf("HOLDING path=%s seconds=%.2f\n", path, *seconds)
	time.Sleep(time.Duration(*seconds * float64(time.Second)))
	if err := port.Close(); err != nil {
		fmt.Printf("RELEASE error %s\n", errInfo(err))
		return 1
	}
	fmt.Println("RELEASED")
	return 0
}

func runMatrix(args []string) int {
	fs := flag.NewFlagSet("matrix", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: proto-serial matrix <path>")
		return 2
	}
	path := fs.Arg(0)
	type row struct {
		name string
		cfg  serial.Config
	}
	base := serial.DefaultConfig()
	with := func(fn func(*serial.Config)) serial.Config {
		c := base
		fn(&c)
		return c
	}
	rows := []row{
		{"115200 8N1", base},
		{"921600 8N1", with(func(c *serial.Config) { c.BaudRate = 921600 })},
		{"230400 8N1", with(func(c *serial.Config) { c.BaudRate = 230400 })},
		{"250000 custom 8N1", with(func(c *serial.Config) { c.BaudRate = 250000 })},
		{"460800 8N1", with(func(c *serial.Config) { c.BaudRate = 460800 })},
		{"1000000 8N1", with(func(c *serial.Config) { c.BaudRate = 1000000 })},
		{"115200 8E1", with(func(c *serial.Config) { c.Parity = serial.ParityEven })},
		{"115200 8O1", with(func(c *serial.Config) { c.Parity = serial.ParityOdd })},
		{"115200 8N2", with(func(c *serial.Config) { c.StopBits = serial.StopBitsTwo })},
		{"115200 7E2", with(func(c *serial.Config) {
			c.DataBits = 7
			c.Parity = serial.ParityEven
			c.StopBits = serial.StopBitsTwo
		})},
		{"115200 6N1", with(func(c *serial.Config) { c.DataBits = 6 })},
		{"115200 5N1", with(func(c *serial.Config) { c.DataBits = 5 })},
		{"115200 8N1 mark parity", with(func(c *serial.Config) { c.Parity = serial.ParityMark })},
		{"115200 8N1 space parity", with(func(c *serial.Config) { c.Parity = serial.ParitySpace })},
		{"115200 8N1 stop 1.5", with(func(c *serial.Config) { c.StopBits = serial.StopBitsOnePointFive })},
		{"115200 8N1 hardware flow", with(func(c *serial.Config) { c.FlowControl = serial.FlowControlHardware })},
	}
	mgr := serial.NewManager()
	pass, fail := 0, 0
	for _, r := range rows {
		start := time.Now()
		port, err := mgr.Open(context.Background(), path, r.cfg)
		elapsed := time.Since(start)
		if err != nil {
			fail++
			fmt.Printf("FAIL %-26s open=%s %s\n", r.name, elapsed.Round(time.Microsecond), errInfo(err))
			continue
		}
		celapsed := time.Now()
		cerr := port.Close()
		if cerr != nil {
			fail++
			fmt.Printf("FAIL %-26s open=%s close=%s %s\n", r.name, elapsed.Round(time.Microsecond), time.Since(celapsed).Round(time.Microsecond), errInfo(cerr))
			continue
		}
		pass++
		fmt.Printf("PASS %-26s open=%s close=%s\n", r.name, elapsed.Round(time.Microsecond), time.Since(celapsed).Round(time.Microsecond))
	}
	fmt.Printf("SUMMARY pass=%d fail=%d total=%d\n", pass, fail, len(rows))
	return 0
}

func runReconnect(args []string) int {
	fs := flag.NewFlagSet("reconnect", flag.ContinueOnError)
	var cf configFlags
	addConfigFlags(fs, &cf)
	duration := fs.Duration("duration", 20*time.Second, "how long to run")
	heartbeat := fs.Duration("heartbeat", 0, "optional write heartbeat interval (0=off)")
	dtr := fs.String("dtr", "", "set DTR intent after connect (on|off); replayed after reconnect")
	rts := fs.String("rts", "", "set RTS intent after connect (on|off); replayed after reconnect")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: proto-serial reconnect [flags] <path>")
		return 2
	}
	path := fs.Arg(0)
	cfg, err := cf.config()
	if err != nil {
		fmt.Printf("RECONNECT config error %s\n", errInfo(err))
		return 2
	}
	var dtrSet, rtsSet, dtrVal, rtsVal bool
	if *dtr != "" {
		dtrVal, err = parseOnOff(*dtr)
		if err != nil {
			fmt.Fprintf(os.Stderr, "bad --dtr: %v\n", err)
			return 2
		}
		dtrSet = true
	}
	if *rts != "" {
		rtsVal, err = parseOnOff(*rts)
		if err != nil {
			fmt.Fprintf(os.Stderr, "bad --rts: %v\n", err)
			return 2
		}
		rtsSet = true
	}
	mgr := serial.NewManager()
	sess, err := serial.NewSession(serial.SessionOptions{
		Path: path, Config: cfg, AutoReconnect: true, Connector: mgr,
	})
	if err != nil {
		fmt.Printf("RECONNECT session error %s\n", errInfo(err))
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), *duration)
	defer cancel()
	start := time.Now()
	go func() {
		for {
			select {
			case ev := <-sess.Events():
				fmt.Printf("EVENT t=%s type=%s state=%s attempt=%d ports=%d next=%s err=%v\n",
					time.Since(start).Round(time.Millisecond), ev.Type, ev.State, ev.Attempt, ev.PortCount,
					formatRel(ev.NextRetryAt, start), ev.Err)
			case <-ctx.Done():
				return
			}
		}
	}()
	if err := sess.Connect(ctx); err != nil {
		fmt.Printf("CONNECT error %s\n", errInfo(err))
		return 1
	}
	fmt.Printf("CONNECTED t=%s path=%s\n", time.Since(start).Round(time.Millisecond), path)
	if dtrSet {
		if serr := sess.SetDTR(ctx, dtrVal); serr != nil {
			fmt.Printf("DTR set=%v error %s\n", dtrVal, errInfo(serr))
		} else {
			fmt.Printf("DTR set=%v ok\n", dtrVal)
		}
	}
	if rtsSet {
		if serr := sess.SetRTS(ctx, rtsVal); serr != nil {
			fmt.Printf("RTS set=%v error %s\n", rtsVal, errInfo(serr))
		} else {
			fmt.Printf("RTS set=%v ok\n", rtsVal)
		}
	}
	if *heartbeat > 0 {
		go func() {
			t := time.NewTicker(*heartbeat)
			defer t.Stop()
			for {
				select {
				case <-t.C:
					if sess.State() != serial.StateConnected {
						continue
					}
					_, werr := sess.Write(ctx, []byte("KART-HEARTBEAT\n"))
					fmt.Printf("HEARTBEAT t=%s err=%v\n", time.Since(start).Round(time.Millisecond), werr)
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	for ctx.Err() == nil {
		if sess.State() != serial.StateConnected {
			select {
			case <-time.After(20 * time.Millisecond):
			case <-ctx.Done():
			}
			continue
		}
		buf := make([]byte, 256)
		n, rerr := sess.Read(ctx, buf)
		if rerr != nil {
			if ctx.Err() != nil {
				break
			}
			fmt.Printf("READ error t=%s %s\n", time.Since(start).Round(time.Millisecond), errInfo(rerr))
			continue
		}
		fmt.Printf("READ t=%s n=%d data=%q\n", time.Since(start).Round(time.Millisecond), n, buf[:n])
	}
	fmt.Printf("DONE t=%s state=%s\n", time.Since(start).Round(time.Millisecond), sess.State())
	_ = sess.Disconnect(context.Background())
	return 0
}

func formatRel(t time.Time, start time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return "+" + t.Sub(start).Round(time.Millisecond).String()
}
