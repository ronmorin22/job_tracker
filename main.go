package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// version is set at build time: go build -ldflags "-X main.version=v1.2.3"
var version = "dev"

//go:embed templates/*.html
var templateFS embed.FS

//go:embed static
var staticFS embed.FS

type App struct {
	store     *Store
	resumeDir string
	tmpl      *template.Template
	conf      *ConfigWatcher
	quit      func()
}

// fatal reports a startup error in a message box (a windowless build has no
// console) as well as the log, then exits.
func fatal(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	log.Print(msg)
	showError(msg)
	os.Exit(1)
}

func main() {
	configFlag := flag.String("config", "", `path to the JSON config file (default "<app folder>\config.json")`)
	addrFlag := flag.String("addr", "", "address to listen on (overrides config)")
	dataFlag := flag.String("data", "", "directory for the database and uploaded resumes (overrides config)")
	themeFlag := flag.String("theme", "", "color theme (overrides config): "+strings.Join(Themes, ", "))
	browserFlag := flag.Bool("browser", false, "open in the default web browser instead of the app window")
	serverFlag := flag.Bool("server", false, "only run the web server; don't open a window or browser")
	versionFlag := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *versionFlag {
		fmt.Println("Job Tracker", version)
		return
	}

	dir, err := appDir()
	if err != nil {
		fatal("Could not create the app folder: %v", err)
	}
	if f, err := openLog(dir); err == nil {
		defer f.Close()
	}
	log.Printf("---- Job Tracker %s starting (app folder %s)", version, dir)

	configPath := *configFlag
	if configPath == "" {
		configPath = filepath.Join(dir, "config.json")
		migrateLegacy(dir)
		writeDefaultConfig(configPath)
	}
	cfg, err := loadConfig(configPath)
	if err != nil {
		fatal("Could not read the config file:\n%v", err)
	}
	// A relative data_dir in the file is relative to the file, not to
	// wherever the app happened to be started from.
	if !filepath.IsAbs(cfg.DataDir) {
		cfg.DataDir = filepath.Join(filepath.Dir(configPath), cfg.DataDir)
	}
	if *addrFlag != "" {
		cfg.Addr = *addrFlag
	}
	if *dataFlag != "" {
		cfg.DataDir = *dataFlag
	}
	conf := NewConfigWatcher(configPath, cfg)
	if *themeFlag != "" {
		if !slices.Contains(Themes, *themeFlag) {
			fatal("Unknown theme %q (choices: %s)", *themeFlag, strings.Join(Themes, ", "))
		}
		conf.SetOverride(*themeFlag)
	}
	log.Printf("config: %s, data: %s, theme %q", configPath, cfg.DataDir, conf.Theme())

	mode := "window"
	switch {
	case *serverFlag:
		mode = "server"
	case *browserFlag:
		mode = "browser"
	}

	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		if isRunning(cfg.Addr) {
			log.Printf("already running at %s, opening it", cfg.Addr)
			openUI(mode, pageURL(cfg.Addr), dir)
			return
		}
		log.Printf("%s is in use by another program (%v), picking a free port", cfg.Addr, err)
		if ln, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			fatal("Could not start the web server: %v", err)
		}
	}
	home := pageURL(ln.Addr().String())

	resumeDir := filepath.Join(cfg.DataDir, "resumes")
	if err := os.MkdirAll(resumeDir, 0o755); err != nil {
		fatal("Could not create the data folder: %v", err)
	}
	store, err := OpenStore(filepath.Join(cfg.DataDir, "jobs.json"))
	if err != nil {
		fatal("Could not open your saved applications:\n%v", err)
	}

	tmpl := template.Must(template.New("").Funcs(template.FuncMap{
		"date":       func(t time.Time) string { return t.Format("Jan 2, 2006") },
		"isoDate":    func(t time.Time) string { return t.Format("2006-01-02") },
		"lower":      strings.ToLower,
		"theme":      conf.Theme,
		"themes":     func() []string { return Themes },
		"themeLabel": ThemeLabel,
		"themeCSS":   conf.ColorOverrides,
		"clock":      func(t time.Time) string { return t.Format("3:04 PM") },
		"dtLocal":    func(t time.Time) string { return t.Format("2006-01-02T15:04") },
		"isURL":      func(s string) bool { return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") },
		"daysAgo":    daysAgo,
		"statuses":   func() []string { return Statuses },
		"canQuit":    func() bool { return mode == "browser" },
	}).ParseFS(templateFS, "templates/*.html"))

	quit := make(chan struct{})
	app := &App{store: store, resumeDir: resumeDir, tmpl: tmpl, conf: conf, quit: sync.OnceFunc(func() { close(quit) })}

	static, _ := fs.Sub(staticFS, "static")
	mux := http.NewServeMux()
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	mux.HandleFunc("GET /{$}", app.dashboard)
	mux.HandleFunc("GET /jobs/new", app.newJob)
	mux.HandleFunc("POST /jobs", app.createJob)
	mux.HandleFunc("GET /jobs/{id}/edit", app.editJob)
	mux.HandleFunc("POST /jobs/{id}", app.updateJob)
	mux.HandleFunc("POST /jobs/{id}/delete", app.deleteJob)
	mux.HandleFunc("GET /jobs/{id}/resume", app.downloadResume)
	mux.HandleFunc("POST /settings/theme", app.setTheme)
	mux.HandleFunc("POST /quit", app.quitApp)
	mux.HandleFunc("GET /favicon.png", serveIcon)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, healthToken) })

	srv := &http.Server{Handler: logRequests(sameOriginOnly(mux))}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fatal("The web server stopped: %v", err)
		}
	}()
	log.Printf("Job Tracker running at %s (%s mode)", home, mode)

	switch openUI(mode, home, dir) {
	case "window":
		// The window was closed: we're done.
	default:
		// Browser or server mode: run until Quit is clicked or the process is stopped.
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt)
		select {
		case <-quit:
		case <-sig:
		}
	}
	log.Print("shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
}

const healthToken = "job-tracker ok"

// isRunning reports whether another copy of this app is serving addr.
func isRunning(addr string) bool {
	c := http.Client{Timeout: time.Second}
	resp, err := c.Get(pageURL(addr) + "healthz")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64))
	return string(b) == healthToken
}

// pageURL turns a listen address into a URL a local browser can open.
func pageURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr + "/"
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/"
}

// openUI shows the app and returns the mode actually used. In window mode it
// blocks until the window is closed; if no window can be shown it falls back
// to the browser.
func openUI(mode, home, dir string) string {
	switch mode {
	case "server":
		return mode
	case "window":
		err := runWindow(home, filepath.Join(dir, "webview"))
		if err == nil {
			return mode
		}
		log.Printf("app window unavailable (%v), using the browser", err)
	}
	if err := openBrowser(home); err != nil {
		log.Printf("open browser: %v (open %s yourself)", err, home)
	}
	return "browser"
}

const defaultConfigJSON = `{
  "addr": "127.0.0.1:8080",
  "data_dir": "data",
  "theme": "auto",
  "colors": {}
}
`

// writeDefaultConfig creates a starter config file so there is something to edit.
func writeDefaultConfig(path string) {
	if _, err := os.Stat(path); err == nil {
		return
	}
	if err := os.WriteFile(path, []byte(defaultConfigJSON), 0o644); err != nil {
		log.Printf("write default config: %v", err)
	}
}

// sameOriginOnly rejects form posts that come from other websites, so a page
// open in another tab can't silently delete jobs or change settings.
func sameOriginOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
				if site != "same-origin" && site != "none" {
					http.Error(w, "cross-site request blocked", http.StatusForbidden)
					return
				}
			} else if origin := r.Header.Get("Origin"); origin != "" {
				if u, err := url.Parse(origin); err != nil || u.Host != r.Host {
					http.Error(w, "cross-site request blocked", http.StatusForbidden)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func daysAgo(t time.Time) string {
	today := time.Now().Truncate(24 * time.Hour)
	d := int(today.Sub(t.Truncate(24*time.Hour)).Hours() / 24)
	switch {
	case d <= 0:
		return "today"
	case d == 1:
		return "yesterday"
	default:
		return itoa(d) + " days ago"
	}
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
	})
}
