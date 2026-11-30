package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// XDG autostart: honored by GNOME, KDE and uwsm-managed sessions (Omarchy/Hyprland).
func autostartPath() string {
	return filepath.Join(filepath.Dir(configDir()), "autostart", "drivex.desktop")
}

func desktopEntry(exe string) string {
	// Desktop-entry Exec quoting: wrap in double quotes, escape " ` $ \.
	q := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", "$", `\$`).Replace(exe)
	return fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=DriveX
Comment=Tus nubes montadas con rclone
Exec="%s" --hidden
Terminal=false
X-GNOME-Autostart-enabled=true
`, q)
}

func writeAutostart() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	p := autostartPath()
	want := desktopEntry(exe)
	if cur, _ := os.ReadFile(p); string(cur) == want {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(want), 0o644)
}

// syncAutostart applies the saved preference; first run defaults to on.
// It also rewrites the entry when the binary moved.
func syncAutostart(st *Store) error {
	on := st.Autostart()
	if on == nil {
		v := true
		on = &v
		if err := st.SetAutostart(true); err != nil {
			return err
		}
	}
	if !*on {
		return nil
	}
	return writeAutostart()
}

func (a *App) AutostartEnabled() bool {
	_, err := os.Stat(autostartPath())
	return err == nil
}

func (a *App) SetAutostart(on bool) error {
	if err := a.store.SetAutostart(on); err != nil {
		return err
	}
	if on {
		return writeAutostart()
	}
	if err := os.Remove(autostartPath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// waitTray polls for a tray host: at login the bar may start after DriveX.
func waitTray(timeout time.Duration) bool {
	for end := time.Now().Add(timeout); ; time.Sleep(500 * time.Millisecond) {
		if trayAvailable() {
			return true
		}
		if time.Now().After(end) {
			return false
		}
	}
}
