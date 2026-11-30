package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopEntryQuoting(t *testing.T) {
	e := desktopEntry(`/home/a b/Dri"ve$X`)
	if !strings.Contains(e, `Exec="/home/a b/Dri\"ve\$X" --hidden`) {
		t.Fatalf("bad Exec line:\n%s", e)
	}
}

func TestSyncAutostartDefaultsOnAndRespectsOff(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	st := LoadStore()
	if err := syncAutostart(st); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(autostartPath()); err != nil {
		t.Fatal("first run should create the autostart entry")
	}
	a := &App{store: st}
	if err := a.SetAutostart(false); err != nil {
		t.Fatal(err)
	}
	if err := syncAutostart(LoadStore()); err != nil {
		t.Fatal(err)
	}
	if a.AutostartEnabled() {
		t.Fatal("disabled autostart came back")
	}
	if filepath.Dir(filepath.Dir(autostartPath())) != os.Getenv("XDG_CONFIG_HOME") {
		t.Fatalf("unexpected path %s", autostartPath())
	}
}
