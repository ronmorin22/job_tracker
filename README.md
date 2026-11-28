# Job Tracker

A small job application tracker written in Go. On Windows it runs as a standalone desktop app in its own window; it can also run in any web browser.

## Features

- **Dashboard** listing every application, newest first, with the date applied and how long ago that was
- **Job posting link** stored for each application (opens in a new tab)
- **Resume upload**: attach the exact resume you sent (PDF, DOC/DOCX, TXT, MD, RTF, ODT, up to 10 MB), then view or download it later
- Status tracking (Applied, Interviewing, Offer, Rejected, Ghosted, Withdrawn) with colored badges
- **Interview scheduling**: when status is *Interviewing*, add one or more interviews (date/time, round, location or meeting link)
- **Calendar** on the dashboard showing all interviews by month, plus an "Upcoming interviews" list
- Summary stats: total, last 7 days, interviewing, offers, response rate
- Search by company/title and filter by status
- Notes field for recruiter names, salary ranges, next steps

## Build the desktop app (Windows)

```powershell
.\build.ps1
```

This creates `dist\JobTracker.exe`, a single self-contained file (no console window). Double-click it, or pin it to the Start menu or taskbar. Copy it anywhere you like.

- The app opens in its own window (uses the Microsoft Edge WebView2 runtime built into Windows 10/11). Closing the window quits the app.
- Job posting and meeting links open in your normal browser.
- Starting it again while it's already running just opens another window onto the same app.
- `.\build.ps1 -Console` builds a version that shows its log in a console, useful for troubleshooting.

## Installer

Each release includes `JobTracker-Setup-vX.Y.Z.exe`, a normal Windows installer:

- Installs for the current user without needing admin rights (or for all users, if you choose and have admin rights).
- Adds a Start menu shortcut, and optionally a desktop shortcut.
- Installing a newer version upgrades in place; a running Job Tracker is closed first.
- Uninstall from **Settings → Apps**. Your applications and resumes in `%APPDATA%\JobTracker` are kept.

The installer isn't code-signed, so Windows SmartScreen may show "Windows protected your PC" the first time. Click **More info → Run anyway**.

To build it locally, install [Inno Setup 6](https://jrsoftware.org/isinfo.php) (`winget install JRSoftware.InnoSetup`), then:

```powershell
.\build-installer.ps1 -Version v1.2.0   # -> dist\JobTracker-Setup-v1.2.0.exe
```

## Releases

GitHub Actions builds releases automatically. To publish one:

```sh
git tag v1.0.0
git push origin v1.0.0
```

The **Release** workflow builds `JobTracker.exe` with that version stamped in, then publishes a GitHub Release containing the installer `JobTracker-Setup-v1.0.0.exe`, the portable `JobTracker-v1.0.0-windows-amd64.zip` and `SHA256SUMS.txt`, with notes generated from the commits since the last release. Tags with a hyphen (`v1.1.0-beta.1`) are published as pre-releases.

The **CI** workflow runs on every push to `main` and every pull request: it checks formatting, vets, tests, builds the exe and the installer, and attaches both to the run for 14 days.

`JobTracker.exe -version` (on a `-Console` build, or `go run . -version`) prints the version, and the log file records it at every start.

## Run during development

```sh
go run .            # app window
go run . -browser   # in your default browser (use the Quit button in the top bar to stop)
go run . -server    # web server only, open the address yourself; Ctrl+C to stop
```

## Where your data lives

Everything is kept in your app folder, `%APPDATA%\JobTracker` (e.g. `C:\Users\<you>\AppData\Roaming\JobTracker`):

| Path               | What it is                                       |
|--------------------|--------------------------------------------------|
| `config.json`      | Settings (theme, colors, port, data folder)       |
| `data\jobs.json`   | Your applications                                 |
| `data\resumes\`    | Uploaded resumes                                  |
| `job_tracker.log`  | Log file (restarted when it passes 1 MB)          |
| `webview\`         | The app window's browser cache                    |

To back up, copy that folder. On first run, an existing `data` folder from the project folder (or next to the exe, or one level above it) is moved there, and `config.json` is copied.

On Linux/macOS the app folder is `~/.config/JobTracker` or `~/Library/Application Support/JobTracker`, and the app opens in your browser.

## Configuration

Settings live in `config.json` in the app folder (or the file given with `-config`). Any field can be left out. A relative `data_dir` is relative to the config file's folder.

```json
{
  "addr": "127.0.0.1:8080",
  "data_dir": "data",
  "theme": "ocean",
  "colors": { "accent": "#ff6b00" }
}
```

| Field      | Default          | Description                                             |
|------------|------------------|---------------------------------------------------------|
| `addr`     | `127.0.0.1:8080` | Address to listen on (restart to apply)                 |
| `data_dir` | `data`           | Folder for `jobs.json` and uploaded resumes (restart)   |
| `theme`    | `auto`           | Color theme, applied live on the next page load         |
| `colors`   | none             | Override individual theme colors, applied live          |

**Themes:** `auto` (follows your OS light/dark setting), `light`, `dark`, `ocean`, `forest`, `sunset`, `midnight`, `high-contrast`.

**Color overrides:** `bg`, `surface`, `text`, `muted`, `border`, `accent`, `accent-text`, `danger`. Values can be hex (`#2f6fde`), a color name, or `rgb()`/`hsl()`.

You can also change the theme from the **Theme** dropdown in the top bar of the app; it applies immediately and is saved to `config.json`.

Command-line flags override the file: `-config`, `-addr`, `-data`, `-theme` (picking a theme in the app replaces a `-theme` flag until restart), plus `-browser` and `-server` (see above). If the configured port is taken by another program, the app picks a free one automatically.

To add your own theme, copy one of the `:root[data-theme="..."]` blocks in `static/style.css`, rename it, and add the name to `Themes` in `config.go`.

## Project layout

```
main.go             startup, routes, window/browser/server modes
handlers.go         HTTP handlers, form parsing, resume upload/download
store.go            JSON-file-backed storage
calendar.go         interview calendar
config.go           config file, themes
appdir.go           app folder, first-run migration, log file
desktop_windows.go  app window (WebView2), Windows helpers
desktop_other.go    fallbacks for Linux/macOS
icon.go             serves the app icon
internal/appicon/   app icon, drawn in code (PNG and .ico)
tools/mkicon/       writes the .ico for the installer
build.ps1           builds dist\JobTracker.exe
build-installer.ps1 builds dist\JobTracker-Setup-<version>.exe
installer/          Inno Setup script
templates/          HTML templates (embedded into the binary)
static/style.css    styles (embedded into the binary)
```
