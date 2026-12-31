package serial

import (
	"errors"
	"testing"
)

func TestDefaultConfigIsValid(t *testing.T) {
	cfg := DefaultConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("DefaultConfig().Validate() = %v, want nil", err)
	}
	if cfg.BaudRate != 115200 || cfg.DataBits != 8 || cfg.StopBits != StopBitsOne || cfg.Parity != ParityNone || cfg.FlowControl != FlowControlNone {
		t.Fatalf("unexpected default config: %+v", cfg)
	}
	if cfg.InitialSignals != nil {
		t.Fatalf("InitialSignals default = %+v, want nil (leave lines untouched)", cfg.InitialSignals)
	}
}

func TestConfigValidateRejectsInvalidValues(t *testing.T) {
	base := DefaultConfig()
	tests := []struct {
		name string
		mut  func(*Config)
	}{
		{"zero baud", func(c *Config) { c.BaudRate = 0 }},
		{"negative baud", func(c *Config) { c.BaudRate = -1 }},
		{"baud above max", func(c *Config) { c.BaudRate = 10_000_001 }},
		{"data bits too low", func(c *Config) { c.DataBits = 4 }},
		{"data bits too high", func(c *Config) { c.DataBits = 9 }},
		{"unknown stop bits", func(c *Config) { c.StopBits = StopBits("3") }},
		{"empty stop bits", func(c *Config) { c.StopBits = "" }},
		{"unknown parity", func(c *Config) { c.Parity = Parity("weird") }},
		{"unknown flow control", func(c *Config) { c.FlowControl = FlowControl("software") }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base
			tc.mut(&cfg)
			err := cfg.Validate()
			if err == nil {
				t.Fatalf("Validate() = nil, want error")
			}
			if got := KindOf(err); got != KindInvalidConfig {
				t.Fatalf("KindOf(%v) = %q, want %q", err, got, KindInvalidConfig)
			}
		})
	}
}

func TestConfigValidateAcceptsDocumentedRange(t *testing.T) {
	cases := []Config{
		{BaudRate: 1, DataBits: 5, StopBits: StopBitsOne, Parity: ParityNone, FlowControl: FlowControlNone},
		{BaudRate: 10_000_000, DataBits: 8, StopBits: StopBitsTwo, Parity: ParityMark, FlowControl: FlowControlHardware},
		{BaudRate: 921600, DataBits: 7, StopBits: StopBitsOnePointFive, Parity: ParitySpace, FlowControl: FlowControlNone},
		{BaudRate: 250000, DataBits: 6, StopBits: StopBitsOne, Parity: ParityEven},
	}
	for _, cfg := range cases {
		if err := cfg.Validate(); err != nil {
			t.Errorf("Validate(%+v) = %v, want nil", cfg, err)
		}
	}
}

func TestParseHelpers(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want Parity
		ok   bool
	}{
		{"none", ParityNone, true},
		{"ODD", ParityOdd, true},
		{"Even", ParityEven, true},
		{"mark", ParityMark, true},
		{"space", ParitySpace, true},
		{"", "", false},
		{"parity", "", false},
	} {
		got, err := ParseParity(tc.in)
		if tc.ok {
			if err != nil || got != tc.want {
				t.Errorf("ParseParity(%q) = %q, %v; want %q, nil", tc.in, got, err, tc.want)
			}
		} else if err == nil {
			t.Errorf("ParseParity(%q) = %q, nil; want error", tc.in, got)
		}
	}
	for _, tc := range []struct {
		in   string
		want StopBits
		ok   bool
	}{
		{"1", StopBitsOne, true},
		{"1.5", StopBitsOnePointFive, true},
		{"2", StopBitsTwo, true},
		{"0", "", false},
		{"3", "", false},
	} {
		got, err := ParseStopBits(tc.in)
		if tc.ok {
			if err != nil || got != tc.want {
				t.Errorf("ParseStopBits(%q) = %q, %v; want %q, nil", tc.in, got, err, tc.want)
			}
		} else if err == nil {
			t.Errorf("ParseStopBits(%q) = %q, nil; want error", tc.in, got)
		}
	}
	for _, tc := range []struct {
		in   string
		want FlowControl
		ok   bool
	}{
		{"none", FlowControlNone, true},
		{"hardware", FlowControlHardware, true},
		{"HARDWARE", FlowControlHardware, true},
		{"software", "", false},
	} {
		got, err := ParseFlowControl(tc.in)
		if tc.ok {
			if err != nil || got != tc.want {
				t.Errorf("ParseFlowControl(%q) = %q, %v; want %q, nil", tc.in, got, err, tc.want)
			}
		} else if err == nil {
			t.Errorf("ParseFlowControl(%q) = %q, nil; want error", tc.in, got)
		}
	}
}

func TestConfigValidateReturnsStructuredError(t *testing.T) {
	cfg := DefaultConfig()
	cfg.BaudRate = 0
	err := cfg.Validate()
	var serr *Error
	if !errors.As(err, &serr) {
		t.Fatalf("error %T is not *Error: %v", err, err)
	}
	if serr.Kind != KindInvalidConfig {
		t.Fatalf("Kind = %q, want %q", serr.Kind, KindInvalidConfig)
	}
	if serr.Error() == "" {
		t.Fatal("empty error message")
	}
}
