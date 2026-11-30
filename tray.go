package main

import (
	_ "embed"
	"fmt"
	"sort"
	"time"

	"fyne.io/systray"
	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

var (
	//go:embed assets/tray.png
	trayIdle []byte
	//go:embed assets/tray-sync.png
	traySync []byte
	//go:embed assets/tray-error.png
	trayError []byte
)

// trayAvailable reports whether a StatusNotifierItem host is running
// (Waybar, quickshell, KDE, GNOME with the AppIndicator extension...).
func trayAvailable() bool {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return false
	}
	defer conn.Close()
	var has bool
	err = conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, "org.kde.StatusNotifierWatcher").Store(&has)
	return err == nil && has
}

type tray struct {
	a       *App
	status  *systray.MenuItem
	folders *systray.MenuItem
	items   map[string]*systray.MenuItem
	icon    string
}

func (a *App) startTray() (end func()) {
	t := &tray{a: a, items: map[string]*systray.MenuItem{}}
	start, end := systray.RunWithExternalLoop(t.ready, func() {})
	start()
	return end
}

func (t *tray) ready() {
	systray.SetIcon(trayIdle)
	systray.SetTitle("DriveX")
	systray.SetTooltip("DriveX")
	systray.SetOnTapped(t.a.showWindow)

	open := systray.AddMenuItem("Abrir DriveX", "")
	t.status = systray.AddMenuItem("Conectando…", "")
	t.status.Disable()
	systray.AddSeparator()
	t.folders = systray.AddMenuItem("Carpetas", "Abrir una nube montada")
	t.folders.Hide()
	systray.AddSeparator()
	quit := systray.AddMenuItem("Salir", "Las nubes siguen montadas aunque salgas")

	go func() {
		for {
			select {
			case <-open.ClickedCh:
				t.a.showWindow()
			case <-quit.ClickedCh:
				runtime.Quit(t.a.ctx)
				return
			}
		}
	}()
	go func() {
		for {
			t.refresh()
			time.Sleep(5 * time.Second)
		}
	}()
}

// refresh updates icon, status line and folder shortcuts from the mounts.
func (t *tray) refresh() {
	st, err := t.a.MountStatuses()
	if err != nil {
		t.set("error", "Servicio de rclone no disponible")
		return
	}
	names := make([]string, 0, len(st))
	var pending, errored int64
	for n, s := range st {
		names = append(names, n)
		if s.Cache != nil {
			pending += s.Cache.Pending()
			errored += s.Cache.ErroredFiles
			if s.Cache.OutOfSpace {
				errored++
			}
		}
	}
	sort.Strings(names)
	switch {
	case errored > 0:
		t.set("error", fmt.Sprintf("%d archivo(s) con error", errored))
	case pending > 0:
		t.set("sync", fmt.Sprintf("Subiendo %d archivo(s)…", pending))
	case len(names) == 0:
		t.set("idle", "Ninguna nube montada")
	default:
		t.set("idle", fmt.Sprintf("Todo sincronizado · %d montada(s)", len(names)))
	}

	// Menu items can't be removed, only hidden: keep one per remote ever seen.
	mounted := map[string]bool{}
	for _, n := range names {
		mounted[n] = true
		if _, ok := t.items[n]; !ok {
			item := t.folders.AddSubMenuItem(n, "")
			t.items[n] = item
			go func(name string) {
				for range item.ClickedCh {
					_ = t.a.OpenFolder(name)
				}
			}(n)
		}
	}
	for n, item := range t.items {
		if mounted[n] {
			item.Show()
		} else {
			item.Hide()
		}
	}
	if len(names) > 0 {
		t.folders.Show()
	} else {
		t.folders.Hide()
	}
}

func (t *tray) set(icon, status string) {
	if icon != t.icon {
		t.icon = icon
		systray.SetIcon(map[string][]byte{"idle": trayIdle, "sync": traySync, "error": trayError}[icon])
	}
	t.status.SetTitle(status)
	systray.SetTooltip("DriveX · " + status)
}

func (a *App) showWindow() {
	runtime.WindowShow(a.ctx)
	runtime.WindowUnminimise(a.ctx)
}
