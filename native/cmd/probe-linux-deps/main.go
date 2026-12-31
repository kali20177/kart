//go:build linux

// Command probe-linux-deps exercises Viva's Linux file dialogs and notification
// path so ticket 07's dependency matrix (desktop portal, zenity, kdialog,
// notify-send) can be checked on an Ubuntu 22.04/24.04/26.04 host.
//
// It is a manual probe, not part of the app build and not run on macOS:
//
//	go run ./cmd/probe-linux-deps -what open     # open-file dialog; cancel to finish
//	go run ./cmd/probe-linux-deps -what save     # save-file dialog; cancel to finish
//	go run ./cmd/probe-linux-deps -what dir      # directory dialog; cancel to finish
//	go run ./cmd/probe-linux-deps -what notify   # one desktop notification
//
// Each line is `<probe>: kind=<ok|canceled|unsupported|error> ...`. Run it once
// with the desktop portal available, then with the portal stopped and each of
// zenity/kdialog removed in turn, and once with neither installed: the
// `unsupported` error should name the missing dependency. See
// docs/m0/ticket-07-platform-packaging.md for the matrix and expected results.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	vivaapp "github.com/vivaui/viva/app"
)

func classify(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, vivaapp.ErrCanceled):
		return "canceled"
	case errors.Is(err, vivaapp.ErrUnsupported):
		return "unsupported"
	default:
		return "error"
	}
}

func printResult(name string, value string, err error) {
	if err != nil {
		fmt.Printf("%s: kind=%s error=%q\n", name, classify(err), err.Error())
		return
	}
	fmt.Printf("%s: kind=%s value=%q\n", name, classify(err), value)
}

func main() {
	what := flag.String("what", "all", "comma-separated list of open, save, dir, notify, or all")
	title := flag.String("title", "KART dependency probe", "dialog and notification title")
	flag.Parse()

	tests := strings.Split(*what, ",")
	if len(tests) == 1 && tests[0] == "all" {
		tests = []string{"open", "save", "dir", "notify"}
	}
	exit := 0
	for _, test := range tests {
		switch strings.TrimSpace(test) {
		case "open":
			files, err := vivaapp.OpenFiles(vivaapp.OpenFileOptions{Title: *title})
			printResult("open-files", strings.Join(files, ","), err)
		case "save":
			path, err := vivaapp.SaveFile(vivaapp.SaveFileOptions{
				Title: *title, SuggestedName: "kart-probe.txt", DefaultExtension: "txt",
				Filters: []vivaapp.FileFilter{{Name: "Text", Pattern: "*.txt"}},
			})
			printResult("save-file", path, err)
		case "dir":
			dir, err := vivaapp.OpenDirectory(vivaapp.OpenDirectoryOptions{Title: *title})
			printResult("open-directory", dir, err)
		case "notify":
			err := vivaapp.SendNotification(vivaapp.Notification{Title: *title, Body: "KART Linux dependency probe"})
			printResult("notification", "", err)
		default:
			fmt.Fprintf(os.Stderr, "probe-linux-deps: unknown probe %q\n", test)
			exit = 2
		}
	}
	os.Exit(exit)
}
