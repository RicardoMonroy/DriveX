package main

import (
	"context"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func TestRCOverUnixSocket(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "rc.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/operations/about":
			w.Write([]byte(`{"total":100,"used":40}`))
		default:
			w.WriteHeader(500)
			w.Write([]byte(`{"error":"boom\ndetails"}`))
		}
	})}
	go srv.Serve(ln)
	defer srv.Close()

	rc := NewRC(sock)
	var q Quota
	if err := rc.Call(context.Background(), "operations/about", map[string]any{"fs": "x:"}, &q); err != nil {
		t.Fatal(err)
	}
	if *q.Total != 100 || *q.Used != 40 || q.Free != nil {
		t.Fatalf("bad quota %+v", q)
	}
	err = rc.Call(context.Background(), "nope", map[string]any{}, nil)
	if err == nil || !strings.HasPrefix(err.Error(), "boom") {
		t.Fatalf("want boom error, got %v", err)
	}
}

func TestFriendlyError(t *testing.T) {
	msg, url := friendlyError("Error 403: Enable it by visiting https://console.developers.google.com/apis/api/drive.googleapis.com/overview?project=1 then retry.\nmore")
	if url != "https://console.developers.google.com/apis/api/drive.googleapis.com/overview?project=1" || msg == "" {
		t.Fatalf("got %q %q", msg, url)
	}
	if m, u := friendlyError("plain\nx"); m != "plain" || u != "" {
		t.Fatalf("got %q %q", m, u)
	}
}

func TestAuthErrorDetection(t *testing.T) {
	for _, m := range []string{
		`couldn't find root directory ID: oauth2: "invalid_grant" "Token has been expired or revoked."`,
		"AADSTS700082: The refresh token has expired due to inactivity.",
	} {
		if !isAuthError(m) {
			t.Fatalf("missed auth error %q", m)
		}
		if msg, _ := friendlyError(m); !strings.Contains(msg, "Reconectar") {
			t.Fatalf("unfriendly %q", msg)
		}
	}
	if isAuthError("Error 403: Google Drive API has not been used in project 1") {
		t.Fatal("API-disabled error is not an auth error")
	}
}
