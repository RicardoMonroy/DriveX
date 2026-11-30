package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// RC talks to `rclone rcd` over a unix socket. The socket lives in
// $XDG_RUNTIME_DIR (mode 0700), so only this user can reach it and no
// password is needed.
type RC struct {
	sock string
	http *http.Client
}

func NewRC(sock string) *RC {
	return &RC{
		sock: sock,
		http: &http.Client{
			Timeout: 60 * time.Second,
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					return (&net.Dialer{}).DialContext(ctx, "unix", sock)
				},
			},
		},
	}
}

func defaultSocket() string {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = fmt.Sprintf("/run/user/%d", os.Getuid())
	}
	return filepath.Join(dir, "drivex", "rcd.sock")
}

// Call POSTs params to an rc method and decodes the JSON reply into out (may be nil).
func (rc *RC) Call(ctx context.Context, method string, params any, out any) error {
	body, err := json.Marshal(params)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://rclone/"+method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := rc.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&e)
		if e.Error == "" {
			e.Error = resp.Status
		}
		return fmt.Errorf("%s", e.Error)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (rc *RC) Alive(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return rc.Call(ctx, "rc/noop", map[string]any{}, nil) == nil
}

const unitName = "drivex-rcd.service"

func unitContent(rclonePath, exe, cache string) string {
	// %t = $XDG_RUNTIME_DIR; RuntimeDirectory creates %t/drivex with mode 0700.
	// ExecStartPost remounts saved mounts at login; "-" keeps the daemon up if one fails.
	return fmt.Sprintf(`[Unit]
Description=DriveX rclone daemon (mounts survive closing the GUI)

[Service]
ExecStart=%q rcd --rc-addr unix://%%t/drivex/rcd.sock --rc-no-auth --cache-dir %q
ExecStartPost=-%q --remount
RuntimeDirectory=drivex
RuntimeDirectoryMode=0700
Restart=on-failure

[Install]
WantedBy=default.target
`, rclonePath, cache, exe)
}

func systemctl(args ...string) error {
	if out, err := exec.Command("systemctl", append([]string{"--user"}, args...)...).CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl %s: %s", args[0], strings.TrimSpace(string(out)))
	}
	return nil
}

// EnsureDaemon keeps the systemd user unit current and running.
func (rc *RC) EnsureDaemon(ctx context.Context) error {
	rclone, err := exec.LookPath("rclone")
	if err != nil {
		return fmt.Errorf("rclone no está instalado")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	unitPath := filepath.Join(cfg, "systemd", "user", unitName)
	want := unitContent(rclone, exe, cacheDir())
	changed := false
	if cur, _ := os.ReadFile(unitPath); string(cur) != want {
		if err := os.MkdirAll(filepath.Dir(unitPath), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(unitPath, []byte(want), 0o644); err != nil {
			return err
		}
		if err := systemctl("daemon-reload"); err != nil {
			return err
		}
		changed = true
	}
	if rc.Alive(ctx) {
		// Apply a changed unit only when nothing is mounted: a restart drops mounts.
		if m, err := rc.mounted(ctx); !changed || err != nil || len(m) > 0 {
			return nil
		}
		if err := systemctl("restart", unitName); err != nil {
			return err
		}
	} else if err := systemctl("enable", "--now", unitName); err != nil {
		return err
	}
	for i := 0; i < 30; i++ {
		if rc.Alive(ctx) {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("el servicio %s no respondió en %s", unitName, rc.sock)
}
