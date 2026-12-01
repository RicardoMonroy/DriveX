package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"sync"
	"time"
)

// Older rclone (Debian 12 / Ubuntu 24.04 ship 1.60) can't serve rc on a
// unix socket, so DriveX falls back to a pinned official build.
const (
	rcloneMinVersion = "1.66.0"
	rclonePinned     = "1.75.2"
)

// SHA-256 of the official zips, copied from downloads.rclone.org/v1.75.2/SHA256SUMS.
var rcloneZipSHA256 = map[string]string{
	"amd64": "349ac8fba6ff65d6247043f1750cdcb518ec5d500ef91463a10d37c0ccdf3702",
	"arm64": "7e1e8d69654941b7b7df84ee74c5f7fb09cce7d5496947fb7bf16b55ff427d10",
}

var (
	rcloneOnce sync.Once
	rcloneBin  string
	rcloneErr  error
)

// rclonePath returns a usable rclone: the system one if new enough, else
// DriveX's own copy, downloading it the first time.
func rclonePath(ctx context.Context) (string, error) {
	rcloneOnce.Do(func() { rcloneBin, rcloneErr = resolveRclone(ctx) })
	return rcloneBin, rcloneErr
}

func localRclone() string {
	d := os.Getenv("XDG_DATA_HOME")
	if d == "" {
		home, _ := os.UserHomeDir()
		d = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(d, "drivex", "bin", "rclone")
}

func resolveRclone(ctx context.Context) (string, error) {
	if p, err := exec.LookPath("rclone"); err == nil && rcloneVersionOK(p) {
		return p, nil
	}
	local := localRclone()
	if rcloneVersionOK(local) {
		return local, nil
	}
	if err := downloadRclone(ctx, local); err != nil {
		return "", fmt.Errorf("no se pudo descargar rclone %s: %w", rclonePinned, err)
	}
	return local, nil
}

var rcloneVersionRe = regexp.MustCompile(`rclone v(\d+)\.(\d+)\.(\d+)`)

func rcloneVersionOK(path string) bool {
	out, err := exec.Command(path, "version").Output()
	if err != nil {
		return false
	}
	return versionAtLeast(string(out), rcloneMinVersion)
}

// versionAtLeast parses `rclone version` output and compares to min (x.y.z).
func versionAtLeast(versionOutput, min string) bool {
	m := rcloneVersionRe.FindStringSubmatch(versionOutput)
	if m == nil {
		return false
	}
	want := regexp.MustCompile(`\d+`).FindAllString(min, 3)
	for i := 0; i < 3; i++ {
		got, _ := strconv.Atoi(m[i+1])
		w, _ := strconv.Atoi(want[i])
		if got != w {
			return got > w
		}
	}
	return true
}

func downloadRclone(ctx context.Context, dst string) error {
	arch := runtime.GOARCH
	sum, ok := rcloneZipSHA256[arch]
	if !ok {
		return fmt.Errorf("arquitectura %s no soportada; instala rclone %s o superior", arch, rcloneMinVersion)
	}
	name := fmt.Sprintf("rclone-v%s-linux-%s", rclonePinned, arch)
	url := fmt.Sprintf("https://downloads.rclone.org/v%s/%s.zip", rclonePinned, name)

	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 200<<20))
	if err != nil {
		return err
	}
	if got := sha256.Sum256(data); hex.EncodeToString(got[:]) != sum {
		return fmt.Errorf("checksum de %s no coincide", url)
	}
	return installRcloneFromZip(data, name+"/rclone", dst)
}

// installRcloneFromZip writes the binary atomically so a half-written file
// is never picked up as a valid rclone.
func installRcloneFromZip(data []byte, member, dst string) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	for _, f := range zr.File {
		if f.Name != member {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		defer rc.Close()
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		tmp, err := os.CreateTemp(filepath.Dir(dst), ".rclone-*")
		if err != nil {
			return err
		}
		defer os.Remove(tmp.Name())
		if _, err := io.Copy(tmp, rc); err != nil {
			tmp.Close()
			return err
		}
		if err := tmp.Chmod(0o755); err != nil {
			tmp.Close()
			return err
		}
		if err := tmp.Close(); err != nil {
			return err
		}
		return os.Rename(tmp.Name(), dst)
	}
	return fmt.Errorf("%s no está en el zip", member)
}
