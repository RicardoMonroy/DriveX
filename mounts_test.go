package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestRemoveCacheGuard(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "vfs", "gdrive")
	os.MkdirAll(inside, 0o755)
	for _, bad := range []string{root, "/", filepath.Join(root, ".."), "/home"} {
		if err := removeCache(root, bad); err == nil {
			t.Fatalf("removeCache allowed %q", bad)
		}
	}
	if err := removeCache(root, inside); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(inside); !os.IsNotExist(err) {
		t.Fatal("cache dir not removed")
	}
}

// End-to-end against a real rclone rcd + FUSE, using an env-defined alias
// remote so the user's rclone.conf is never touched.
func TestMountUnmountFreeSpace(t *testing.T) {
	if _, err := exec.LookPath("rclone"); err != nil {
		t.Skip("rclone not installed")
	}
	if _, err := exec.LookPath("fusermount3"); err != nil {
		t.Skip("fusermount3 not installed")
	}
	tmp := t.TempDir()
	src, mnt, cache := filepath.Join(tmp, "src"), filepath.Join(tmp, "mnt"), filepath.Join(tmp, "cache")
	os.MkdirAll(src, 0o755)
	sock := filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), fmt.Sprintf("dxt-%d.sock", os.Getpid()))
	cmd := exec.Command("rclone", "rcd", "--rc-addr", "unix://"+sock, "--rc-no-auth", "--cache-dir", cache)
	cmd.Env = append(os.Environ(), "RCLONE_CONFIG_DXTEST_TYPE=alias", "RCLONE_CONFIG_DXTEST_REMOTE="+src)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait(); os.Remove(sock) }()

	ctx := context.Background()
	rc := NewRC(sock)
	for i := 0; i < 50 && !rc.Alive(ctx); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	cfg := MountCfg{MountPoint: mnt, CacheGB: 1}
	if err := rc.mount(ctx, "dxtest", cfg); err != nil {
		t.Fatal(err)
	}
	defer rc.Call(ctx, "mount/unmountall", map[string]any{}, nil)

	if err := os.WriteFile(filepath.Join(mnt, "nuevo.txt"), []byte("hola"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := rc.safeUnmount(ctx, "dxtest", mnt); err == nil {
		t.Fatal("unmount allowed with a pending upload")
	}
	var cs *CacheStats
	for i := 0; i < 100; i++ {
		var err error
		if cs, err = rc.cacheStats(ctx, "dxtest"); err == nil && cs.Pending() == 0 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if cs, err := rc.safeUnmount(ctx, "dxtest", mnt); err != nil {
		t.Fatal(err)
	} else if err := removeCache(cache, cs.Path); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(src, "nuevo.txt")); err != nil || string(b) != "hola" {
		t.Fatalf("file not uploaded: %q %v", b, err)
	}
	m, err := rc.mounted(ctx)
	if err != nil || len(m) != 0 {
		t.Fatalf("still mounted: %v %v", m, err)
	}
}

// Reconnect unmounts without waiting for uploads; they must resume on remount.
func TestPendingUploadSurvivesRemount(t *testing.T) {
	if _, err := exec.LookPath("rclone"); err != nil {
		t.Skip("rclone not installed")
	}
	if _, err := exec.LookPath("fusermount3"); err != nil {
		t.Skip("fusermount3 not installed")
	}
	tmp := t.TempDir()
	src, mnt, cache := filepath.Join(tmp, "src"), filepath.Join(tmp, "mnt"), filepath.Join(tmp, "cache")
	os.MkdirAll(src, 0o755)
	sock := filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), fmt.Sprintf("dxr-%d.sock", os.Getpid()))
	cmd := exec.Command("rclone", "rcd", "--rc-addr", "unix://"+sock, "--rc-no-auth", "--cache-dir", cache)
	cmd.Env = append(os.Environ(), "RCLONE_CONFIG_DXTEST_TYPE=alias", "RCLONE_CONFIG_DXTEST_REMOTE="+src)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait(); os.Remove(sock) }()
	ctx := context.Background()
	rc := NewRC(sock)
	for i := 0; i < 50 && !rc.Alive(ctx); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	cfg := MountCfg{MountPoint: mnt, CacheGB: 1}
	if err := rc.mount(ctx, "dxtest", cfg); err != nil {
		t.Fatal(err)
	}
	defer rc.Call(ctx, "mount/unmountall", map[string]any{}, nil)
	if err := os.WriteFile(filepath.Join(mnt, "pend.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if err := rc.Call(ctx, "mount/unmount", map[string]any{"mountPoint": mnt}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(src, "pend.txt")); err == nil {
		t.Skip("upload finished before unmount; nothing to verify")
	}
	rc.Call(ctx, "fscache/clear", map[string]any{}, nil)
	if err := rc.mount(ctx, "dxtest", cfg); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 60; i++ {
		if b, err := os.ReadFile(filepath.Join(src, "pend.txt")); err == nil && string(b) == "x" {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatal("pending upload was lost across unmount/remount")
}
