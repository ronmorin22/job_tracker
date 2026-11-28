//go:build !windows

package main

import (
	"errors"
	"os/exec"
	"runtime"
)

var errNoWindow = errors.New("the app window is only available on Windows")

func runWindow(pageURL, dataPath string) error { return errNoWindow }

func openBrowser(u string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", u).Start()
	}
	return exec.Command("xdg-open", u).Start()
}

func showError(msg string) {}
