package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"

	"github.com/EchoMusicApp/Echo-Music/internal/m3"
)

const (
	updateDownloadURL      = "https://desktop.echomusic.fun/update"
	githubLatestReleaseURL = "https://api.github.com/repos/EchoMusicApp/Desktop/releases/latest"
	updateCheckTimeout     = 10 * time.Second
)

type updateState struct {
	check       task
	checkedOnce bool
	lastChecked time.Time
	available   string
	dialogOpen  bool
	// installed is the version the updater installed in the background; it
	// runs from the next launch.
	installed string
	// idleSince is when the window was last seen hidden with nothing playing,
	// zero otherwise.
	idleSince time.Time
}

// relaunchWhenIdleAfter is how long the app waits, hidden in the tray with
// nothing playing, before it restarts into an update installed in the
// background.
const relaunchWhenIdleAfter = 5 * time.Minute

// selfUpdates reports whether this copy installs updates itself, through
// MyGo's signed updater: installed builds made with the update key. Others,
// such as development builds and package-manager installs, only point to
// the download page.
func (a *app) selfUpdates() bool { return a.desktop.updates() }

// setupUpdates connects the update window of MyGo's updater plugin to the
// app. The first time, it turns on installing updates in the background,
// so they arrive without asking; the user can turn it off in Settings or
// in the update window.
func (a *app) setupUpdates() {
	if !a.selfUpdates() {
		return
	}
	if !a.settings.AutoInstallSet {
		updater.SetAutomaticDownloads(true)
		a.settings.AutoInstallSet = true
		a.saveSettings()
	}
	updater.OnChange(a.refresh)
	updater.OnInstalled(func() {
		version := updater.AvailableVersion()
		if version == "" {
			version = "The new version"
		} else {
			version = "Echo Music " + version
		}
		a.updates.installed = version
		a.notice = version + " is installed and opens the next time Echo Music starts."
		a.refresh()
	})
	a.every(time.Minute, func() { a.update(a.relaunchIntoUpdateWhenIdle) })
}

// relaunchIntoUpdateWhenIdle restarts the app into an installed update once
// it has waited in the tray, with nothing playing, for a while: the update
// takes effect without interrupting anyone.
func (a *app) relaunchIntoUpdateWhenIdle() {
	win := a.desktop.window()
	if win == nil {
		return
	}
	idle := !win.IsVisible() && !a.player.Playing()
	var relaunch bool
	a.updates.idleSince, relaunch = idleRelaunch(a.updates.installed != "", idle, a.updates.idleSince, time.Now())
	if relaunch {
		a.persistPlayback()
		mygo.App.Relaunch()
	}
}

// idleRelaunch decides whether to restart into an installed update: only
// after the app has been idle (hidden, nothing playing) for
// relaunchWhenIdleAfter in a row. It returns when the idle time started.
func idleRelaunch(installed, idle bool, since, now time.Time) (time.Time, bool) {
	if !installed || !idle {
		return time.Time{}, false
	}
	if since.IsZero() {
		return now, false
	}
	return since, now.Sub(since) >= relaunchWhenIdleAfter
}

func currentAppVersion() string {
	if v := strings.TrimSpace(mygo.App.Version()); v != "" {
		return v
	}
	return "1.0.1"
}

func (a *app) autoCheckUpdatesOn() bool {
	return a.settings.AutoCheckUpdates == nil || *a.settings.AutoCheckUpdates
}

func (a *app) setAutoCheckUpdates(on bool) {
	v := on
	a.settings.AutoCheckUpdates = &v
	a.saveSettings()
}

func (a *app) checkForUpdates(manual bool) {
	a.updates.checkedOnce = true
	if a.selfUpdates() {
		// The updater plugin checks in the background by itself; asked
		// here, its window shows the result, release notes and Install.
		if manual {
			updater.CheckForUpdates()
		}
		return
	}
	if a.updates.check.busy() {
		return
	}
	startTask(a, &a.updates.check, updateCheckTimeout, func(ctx context.Context) (string, error) {
		return fetchLatestReleaseTag(ctx, githubLatestReleaseURL)
	}, func(tag string, err error) {
		if err != nil {
			if manual {
				a.notice = "Could not check for updates."
			}
			return
		}
		a.updates.lastChecked = time.Now()
		latest := strings.TrimPrefix(strings.TrimSpace(tag), "v")
		current := currentAppVersion()
		if isNewerVersion(latest, current) {
			a.updates.available = latest
			a.updates.dialogOpen = true
			return
		}
		a.updates.available = ""
		if manual {
			a.notice = "Echo Music is up to date."
		}
	})
}

func fetchLatestReleaseTag(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Echo-Music-Desktop")
	resp, err := (&http.Client{Timeout: updateCheckTimeout}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("github releases returned %d", resp.StatusCode)
	}
	var payload struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", err
	}
	return payload.TagName, nil
}

func isNewerVersion(latest, current string) bool {
	a := parseVersionParts(latest)
	b := parseVersionParts(current)
	for i := range max(len(a), len(b)) {
		var av, bv int
		if i < len(a) {
			av = a[i]
		}
		if i < len(b) {
			bv = b[i]
		}
		if av != bv {
			return av > bv
		}
	}
	return false
}

func parseVersionParts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if idx := strings.IndexAny(v, "-+"); idx >= 0 {
		v = v[:idx]
	}
	fields := strings.Split(v, ".")
	parts := make([]int, 0, len(fields))
	for _, f := range fields {
		n, err := strconv.Atoi(f)
		if err != nil {
			n = 0
		}
		parts = append(parts, n)
	}
	return parts
}

func (a *app) updateDialog(c *ui.Context) {
	sc := m3.Of(c).Scheme
	m3.Dialog(c, &a.updates.dialogOpen, 420, func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(36, 36).Radius(m3.Full).Background(sc.PrimaryContainer).Center().Children(func() {
				ui.Icon(c, m3.IconRefresh).FontSize(20).TextColor(sc.OnPrimaryContainer)
			})
			m3.EmphasizedText(c, m3.HeadlineSmall, "Update available").TextColor(sc.OnSurface)
		})
		m3.Text(c, m3.BodyMedium, fmt.Sprintf(
			"Echo Music %s is available (you are on %s). Visit desktop.echomusic.fun/update to download the latest version.",
			a.updates.available, currentAppVersion(),
		)).TextColor(sc.OnSurfaceVariant).LineHeight(1.45)
		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			if m3.Button(c, m3.ButtonSpec{Label: "Later", Kind: m3.TextOnly, Key: "update-later"}).Clicked() {
				a.updates.dialogOpen = false
			}
			if m3.Button(c, m3.ButtonSpec{Label: "Download update", Kind: m3.Filled, Key: "update-download"}).Clicked() {
				a.updates.dialogOpen = false
				spawn(a, func() error { return a.openURL(updateDownloadURL) }, func(err error) {
					if err != nil {
						a.notice = "Could not open " + updateDownloadURL
					}
				})
			}
		})
	})
}
