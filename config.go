package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Themes are defined in static/style.css as [data-theme="<name>"] blocks.
// "auto" follows the operating system's light/dark setting.
var Themes = []string{"auto", "light", "dark", "ocean", "forest", "sunset", "midnight", "high-contrast"}

// ColorKeys are the CSS variables a config file may override.
var ColorKeys = []string{"bg", "surface", "text", "muted", "border", "accent", "accent-text", "danger"}

// safeColor allows hex, named colors and rgb()/hsl() forms, but nothing that
// could break out of a CSS declaration.
var safeColor = regexp.MustCompile(`^(#[0-9a-fA-F]{3,8}|[a-zA-Z]+|(rgb|rgba|hsl|hsla)\([0-9.,%\s/]+\))$`)

type Config struct {
	Addr    string            `json:"addr"`
	DataDir string            `json:"data_dir"`
	Theme   string            `json:"theme"`
	Colors  map[string]string `json:"colors,omitempty"`
}

func defaultConfig() Config {
	return Config{Addr: "127.0.0.1:8080", DataDir: "data", Theme: "auto"}
}

// loadConfig reads path on top of the defaults. A missing file is not an error.
func loadConfig(path string) (Config, error) {
	cfg := defaultConfig()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return defaultConfig(), fmt.Errorf("%s: %w", path, err)
	}
	cfg.Theme = strings.ToLower(strings.TrimSpace(cfg.Theme))
	if cfg.Theme == "" {
		cfg.Theme = "auto"
	}
	if !slices.Contains(Themes, cfg.Theme) {
		log.Printf("config: unknown theme %q, using \"auto\" (choices: %s)", cfg.Theme, strings.Join(Themes, ", "))
		cfg.Theme = "auto"
	}
	for k, v := range cfg.Colors {
		if !slices.Contains(ColorKeys, k) {
			log.Printf("config: ignoring unknown color %q (choices: %s)", k, strings.Join(ColorKeys, ", "))
			delete(cfg.Colors, k)
		} else if !safeColor.MatchString(strings.TrimSpace(v)) {
			log.Printf("config: ignoring invalid value %q for color %q", v, k)
			delete(cfg.Colors, k)
		}
	}
	return cfg, nil
}

// ConfigWatcher reloads the config file when it changes on disk, so the theme
// can be switched without restarting. (addr and data_dir need a restart.)
type ConfigWatcher struct {
	path     string
	mu       sync.Mutex
	modTime  time.Time
	cfg      Config
	override string // theme from the -theme flag; cleared when the user picks one in the app
}

// ThemeLabel is the display name for a theme in the picker.
func ThemeLabel(name string) string {
	switch name {
	case "auto":
		return "Auto (system)"
	case "high-contrast":
		return "High contrast"
	}
	return strings.ToUpper(name[:1]) + name[1:]
}

// SetOverride forces a theme regardless of the config file (used for -theme).
func (w *ConfigWatcher) SetOverride(theme string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.override = theme
}

// SetTheme saves theme to the config file, keeping every other setting in the
// file as it is, and applies it immediately.
func (w *ConfigWatcher) SetTheme(theme string) error {
	if !slices.Contains(Themes, theme) {
		return fmt.Errorf("unknown theme %q", theme)
	}
	w.mu.Lock()
	defer w.mu.Unlock()

	// Edit the raw file rather than re-serialising Config, so values that came
	// from command-line flags are never written into it.
	raw := map[string]json.RawMessage{}
	data, err := os.ReadFile(w.path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &raw); err != nil {
			return fmt.Errorf("%s is not valid JSON, fix it before changing the theme here: %w", w.path, err)
		}
	}
	raw["theme"], _ = json.Marshal(theme)
	out, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	tmp := w.path + ".tmp"
	if err := os.WriteFile(tmp, append(out, '\n'), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, w.path); err != nil {
		return err
	}

	w.cfg.Theme = theme
	w.override = ""
	if info, err := os.Stat(w.path); err == nil {
		w.modTime = info.ModTime()
	}
	log.Printf("config: theme set to %q from the app", theme)
	return nil
}

func NewConfigWatcher(path string, initial Config) *ConfigWatcher {
	w := &ConfigWatcher{path: path, cfg: initial}
	if info, err := os.Stat(path); err == nil {
		w.modTime = info.ModTime()
	}
	return w
}

func (w *ConfigWatcher) Current() Config {
	w.mu.Lock()
	defer w.mu.Unlock()
	info, err := os.Stat(w.path)
	if err != nil || info.ModTime().Equal(w.modTime) {
		return w.cfg
	}
	w.modTime = info.ModTime()
	cfg, err := loadConfig(w.path)
	if err != nil {
		log.Printf("config: reload failed, keeping previous settings: %v", err)
		return w.cfg
	}
	if cfg.Theme != w.cfg.Theme {
		log.Printf("config: theme changed to %q", cfg.Theme)
	}
	w.cfg = cfg
	return cfg
}

func (w *ConfigWatcher) Theme() string {
	cfg := w.Current()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.override != "" {
		return w.override
	}
	return cfg.Theme
}

// ColorOverrides returns a CSS rule for any custom colors, or "" if none.
func (w *ConfigWatcher) ColorOverrides() template.CSS {
	cfg := w.Current()
	if len(cfg.Colors) == 0 {
		return ""
	}
	keys := make([]string, 0, len(cfg.Colors))
	for k := range cfg.Colors {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(":root[data-theme] {")
	for _, k := range keys {
		fmt.Fprintf(&b, " --%s: %s;", k, strings.TrimSpace(cfg.Colors[k]))
	}
	b.WriteString(" }")
	// Safe: keys are from a fixed list and values matched safeColor.
	return template.CSS(b.String())
}
