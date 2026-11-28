package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
)

const appName = "JobTracker"

// appDir is where the standalone app keeps its config, data and log:
// %APPDATA%\JobTracker on Windows, ~/.config/JobTracker on Linux,
// ~/Library/Application Support/JobTracker on macOS.
func appDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, appName)
	return dir, os.MkdirAll(dir, 0o755)
}

// migrateLegacy moves data from the old "run it from the project folder"
// layout into dir, once. It looks in the current directory, next to the
// executable, and one folder above it. config.json is copied (the original may be tracked in git);
// the data folder is moved.
func migrateLegacy(dir string) {
	if _, err := os.Stat(filepath.Join(dir, "config.json")); err == nil {
		return // already set up
	}
	var candidates []string
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, wd)
	}
	if exe, err := os.Executable(); err == nil {
		// The exe's folder, and its parent for builds in <project>\dist.
		candidates = append(candidates, filepath.Dir(exe), filepath.Dir(filepath.Dir(exe)))
	}
	for _, src := range candidates {
		if same(src, dir) {
			continue
		}
		cfgSrc := filepath.Join(src, "config.json")
		dataSrc := filepath.Join(src, "data")
		_, cfgErr := os.Stat(cfgSrc)
		_, dataErr := os.Stat(filepath.Join(dataSrc, "jobs.json"))
		if cfgErr != nil && dataErr != nil {
			continue
		}
		log.Printf("migrate: found existing Job Tracker files in %s", src)
		if cfgErr == nil {
			if err := copyFile(cfgSrc, filepath.Join(dir, "config.json")); err != nil {
				log.Printf("migrate: copy config.json: %v", err)
			} else {
				log.Printf("migrate: copied config.json to %s", dir)
			}
		}
		dataDst := filepath.Join(dir, "data")
		if dataErr == nil {
			if _, err := os.Stat(dataDst); err == nil {
				log.Printf("migrate: %s already exists, leaving %s where it is", dataDst, dataSrc)
			} else if err := moveDir(dataSrc, dataDst); err != nil {
				log.Printf("migrate: move data folder: %v", err)
			} else {
				log.Printf("migrate: moved %s to %s", dataSrc, dataDst)
			}
		}
		return
	}
}

func same(a, b string) bool {
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	return err1 == nil && err2 == nil && filepath.Clean(aa) == filepath.Clean(bb)
}

// moveDir renames src to dst, falling back to copy+delete across drives.
func moveDir(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(p, target)
	})
	if err != nil {
		os.RemoveAll(dst)
		return err
	}
	return os.RemoveAll(src)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// openLog sends the log to <dir>/job_tracker.log (and stderr, when there is one).
// The log is restarted once it grows past 1 MB.
func openLog(dir string) (*os.File, error) {
	path := filepath.Join(dir, "job_tracker.log")
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if info, err := os.Stat(path); err == nil && info.Size() > 1<<20 {
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open log: %w", err)
	}
	// File first: in a windowless build stderr is invalid and MultiWriter
	// stops at the first failing writer.
	log.SetOutput(io.MultiWriter(f, stderrOrDiscard()))
	return f, nil
}

func stderrOrDiscard() io.Writer {
	if _, err := os.Stderr.Stat(); err != nil || errors.Is(err, os.ErrInvalid) {
		return io.Discard
	}
	return os.Stderr
}
