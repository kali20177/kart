package main

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
)

func runtimeHost() string {
	h, err := os.Hostname()
	if err != nil {
		return ""
	}
	return h
}

func runtimeOSVersion() string {
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("sw_vers", "-productVersion").Output(); err == nil {
			return "macOS " + strings.TrimSpace(string(out))
		}
	}
	return runtime.GOOS
}
