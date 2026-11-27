package app

import (
	"testing"
	"time"
)

func TestIdleRelaunchWaitsForAQuietTray(t *testing.T) {
	start := time.Date(2026, 11, 27, 18, 0, 0, 0, time.UTC)

	if since, ok := idleRelaunch(false, true, time.Time{}, start); ok || !since.IsZero() {
		t.Fatal("relaunched without an installed update")
	}
	since, ok := idleRelaunch(true, true, time.Time{}, start)
	if ok || !since.Equal(start) {
		t.Fatalf("first idle check: since=%v relaunch=%v", since, ok)
	}
	if _, ok := idleRelaunch(true, true, since, start.Add(relaunchWhenIdleAfter-time.Second)); ok {
		t.Fatal("relaunched before the idle time passed")
	}
	if _, ok := idleRelaunch(true, true, since, start.Add(relaunchWhenIdleAfter)); !ok {
		t.Fatal("did not relaunch after the idle time")
	}
	// Showing the window or playing starts the wait over.
	if since, ok := idleRelaunch(true, false, since, start.Add(time.Hour)); ok || !since.IsZero() {
		t.Fatalf("busy app: since=%v relaunch=%v", since, ok)
	}
}

func TestUpdateSubtitleTellsAboutAnInstalledUpdate(t *testing.T) {
	a := newTestApp(t)
	a.updates.installed = "Echo Music 1.0.2"
	if got := a.updateSubtitle(); got != "Echo Music 1.0.2 is installed and opens the next time Echo Music starts." {
		t.Fatalf("subtitle = %q", got)
	}
}

func TestBuildsWithoutSelfUpdatesKeepTheDownloadPage(t *testing.T) {
	a := newTestApp(t)
	if a.selfUpdates() {
		t.Fatal("a test build cannot update itself")
	}
	a.setupUpdates() // no updater plugin hooks without updates
}
