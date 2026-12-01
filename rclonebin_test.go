package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestVersionAtLeast(t *testing.T) {
	cases := map[string]bool{
		"rclone v1.60.1-DEV\n- os/version: debian 12": false,
		"rclone v1.66.0\n":  true,
		"rclone v1.75.2\n":  true,
		"rclone v2.0.0\n":   true,
		"rclone v1.65.99\n": false,
		"not rclone output": false,
	}
	for out, want := range cases {
		if got := versionAtLeast(out, rcloneMinVersion); got != want {
			t.Errorf("%q: got %v want %v", out, got, want)
		}
	}
}

func TestInstallRcloneFromZip(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("rclone-vX-linux-amd64/rclone")
	w.Write([]byte("#!/bin/sh\necho rclone v9.9.9\n"))
	zw.Close()
	dst := filepath.Join(t.TempDir(), "bin", "rclone")
	if err := installRcloneFromZip(buf.Bytes(), "rclone-vX-linux-amd64/rclone", dst); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(dst); err != nil || st.Mode().Perm() != 0o755 {
		t.Fatalf("bad install: %v %v", st, err)
	}
	if !rcloneVersionOK(dst) {
		t.Fatal("installed script not accepted as rclone")
	}
	if err := installRcloneFromZip(buf.Bytes(), "missing/rclone", dst); err == nil {
		t.Fatal("missing member must fail")
	}
}
