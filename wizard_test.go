package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseAuthorizeToken(t *testing.T) {
	out := "Paste the following into your remote machine --->\n{\"access_token\":\"a\"}\n<---End paste\n"
	if tok, err := parseAuthorizeToken(out); err != nil || tok != `{"access_token":"a"}` {
		t.Fatalf("got %q %v", tok, err)
	}
	for _, bad := range []string{"", "--->\n<---End paste", "---> nope <---End paste"} {
		if _, err := parseAuthorizeToken(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestValidRemoteName(t *testing.T) {
	existing := []string{"gdrive"}
	for _, ok := range []string{"box", "mi_drive", "Trabajo-2"} {
		if err := validRemoteName(ok, existing); err != nil {
			t.Fatalf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "GDrive", "con espacio", "a:b", "-x", "../x"} {
		if err := validRemoteName(bad, existing); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

// Drives rclone's real config state machine against a throwaway rclone.conf.
func TestCreateRemoteStateMachine(t *testing.T) {
	if _, err := exec.LookPath("rclone"); err != nil {
		t.Skip("rclone not installed")
	}
	conf := filepath.Join(t.TempDir(), "rclone.conf")
	sock := filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), fmt.Sprintf("dxw-%d.sock", os.Getpid()))
	cmd := exec.Command("rclone", "rcd", "--config", conf, "--rc-addr", "unix://"+sock, "--rc-no-auth")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait(); os.Remove(sock) }()
	ctx := context.Background()
	rc := NewRC(sock)
	for i := 0; i < 50 && !rc.Alive(ctx); i++ {
		time.Sleep(100 * time.Millisecond)
	}

	tok := `{"access_token":"x","token_type":"Bearer","refresh_token":"y","expiry":"2030-01-01T00:00:00Z"}`
	if err := rc.createRemote(ctx, "tbox", "box", map[string]any{"token": tok}); err != nil {
		t.Fatal("box:", err)
	}
	if err := rc.createRemote(ctx, "tdrive", "drive", map[string]any{
		"token": tok, "client_id": "id.apps.googleusercontent.com", "client_secret": "s", "scope": "drive",
	}); err != nil {
		t.Fatal("drive:", err)
	}
	newTok := strings.Replace(tok, `"y"`, `"NEW"`, 1)
	if err := rc.updateToken(ctx, "tbox", "box", newTok); err != nil {
		t.Fatal("updateToken:", err)
	}
	b, _ := os.ReadFile(conf)
	got := string(b)
	if !strings.Contains(got, `"refresh_token":"NEW"`) {
		t.Fatalf("token not replaced:\n%s", got)
	}
	for _, want := range []string{"[tbox]", "type = box", "[tdrive]", "client_id = id.apps.googleusercontent.com", "scope = drive", `"refresh_token":"y"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("rclone.conf missing %q:\n%s", want, got)
		}
	}
}

func TestAuthorizeArgsOneDriveDropsSitePermission(t *testing.T) {
	got := authorizeArgs("onedrive", "", "")
	if len(got) != 3 || got[2] != "eyJkaXNhYmxlX3NpdGVfcGVybWlzc2lvbiI6InRydWUifQ" {
		t.Fatalf("got %v", got)
	}
	if got := authorizeArgs("drive", "id", "sec"); strings.Join(got, " ") != "authorize drive id sec" {
		t.Fatalf("got %v", got)
	}
	if got := authorizeArgs("box", "", ""); len(got) != 2 {
		t.Fatalf("got %v", got)
	}
}

func TestDriveClientChoice(t *testing.T) {
	defer func(id, sec string) { defaultDriveClientID, defaultDriveClientSecret = id, sec }(defaultDriveClientID, defaultDriveClientSecret)

	defaultDriveClientID, defaultDriveClientSecret = "", ""
	if _, _, err := driveClient("", ""); err == nil {
		t.Fatal("no default and no own client must fail")
	}
	defaultDriveClientID, defaultDriveClientSecret = "def", "defsec"
	if id, sec, err := driveClient("", ""); err != nil || id != "def" || sec != "defsec" {
		t.Fatalf("default not used: %q %q %v", id, sec, err)
	}
	if id, sec, err := driveClient("own", "ownsec"); err != nil || id != "own" || sec != "ownsec" {
		t.Fatalf("own client not preferred: %q %q %v", id, sec, err)
	}
	if _, _, err := driveClient("own", ""); err == nil {
		t.Fatal("half-filled own client must fail")
	}
}
