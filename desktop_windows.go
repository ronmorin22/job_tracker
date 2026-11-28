//go:build windows

package main

import (
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
	"syscall"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"

	"job_tracker/internal/appicon"
)

var (
	user32                            = syscall.NewLazyDLL("user32.dll")
	procMessageBoxW                   = user32.NewProc("MessageBoxW")
	procCreateIconFromResourceEx      = user32.NewProc("CreateIconFromResourceEx")
	procSendMessageW                  = user32.NewProc("SendMessageW")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
)

func init() {
	// The window must be created and run on one OS thread: keep main() on
	// the thread it started on.
	runtime.LockOSThread()
	// Render crisply on high-DPI screens (PER_MONITOR_AWARE_V2 = -4).
	if procSetProcessDpiAwarenessContext.Find() == nil {
		procSetProcessDpiAwarenessContext.Call(^uintptr(3))
	}
}

var errNoWindow = errors.New("the WebView2 runtime is not available")

// externalLinksJS sends links that would open a new tab (job postings,
// meeting links, resume previews) to the default browser instead.
const externalLinksJS = `
document.addEventListener('click', function (e) {
  var a = e.target.closest && e.target.closest('a[target="_blank"]');
  if (!a || !window.jtOpenExternal) return;
  e.preventDefault();
  window.jtOpenExternal(a.href);
}, true);`

// runWindow shows url in a native window and blocks until it is closed.
func runWindow(pageURL, dataPath string) error {
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus: true,
		DataPath:  dataPath,
		WindowOptions: webview2.WindowOptions{
			Title:  "Job Tracker",
			Width:  1280,
			Height: 860,
			Center: true,
		},
	})
	if w == nil {
		return errNoWindow
	}
	defer w.Destroy()

	setWindowIcon(uintptr(w.Window()))
	if err := w.Bind("jtOpenExternal", func(u string) error {
		p, err := url.Parse(u)
		if err != nil || (p.Scheme != "http" && p.Scheme != "https") {
			return fmt.Errorf("refusing to open %q", u)
		}
		return openBrowser(p.String())
	}); err != nil {
		return err
	}
	w.Init(externalLinksJS)
	w.Navigate(pageURL)
	w.Run()
	return nil
}

func setWindowIcon(hwnd uintptr) {
	if hwnd == 0 || procCreateIconFromResourceEx.Find() != nil {
		return
	}
	data := appicon.PNG()
	const wmSetIcon, iconSmall, iconBig = 0x0080, 0, 1
	for _, v := range []struct{ which, size uintptr }{{iconSmall, 32}, {iconBig, 256}} {
		h, _, _ := procCreateIconFromResourceEx.Call(
			uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)),
			1, 0x00030000, v.size, v.size, 0)
		if h != 0 {
			procSendMessageW.Call(hwnd, wmSetIcon, v.which, h)
		}
	}
}

func openBrowser(u string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
}

// showError tells the user about a fatal problem; a windowless build has no
// console to print to.
func showError(msg string) {
	text, _ := syscall.UTF16PtrFromString(msg)
	title, _ := syscall.UTF16PtrFromString("Job Tracker")
	const mbIconError = 0x10
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), mbIconError)
}
