// Command mkicon writes the app icon as a Windows .ico file, for the installer
// and its shortcuts:
//
//	go run ./tools/mkicon dist/JobTracker.ico
package main

import (
	"fmt"
	"os"

	"job_tracker/internal/appicon"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: mkicon <output.ico>")
		os.Exit(2)
	}
	if err := os.WriteFile(os.Args[1], appicon.ICO(), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
