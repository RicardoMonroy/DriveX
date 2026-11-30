package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// WizardProvider is a provider the add-cloud wizard can set up via OAuth.
type WizardProvider struct {
	Type          string `json:"type"`
	Label         string `json:"label"`
	Color         string `json:"color"`
	NeedsClientID bool   `json:"needsClientId"`
	Note          string `json:"note"`
	GuideURL      string `json:"guideUrl"`
}

var wizardOrder = []string{"drive", "onedrive", "box", "dropbox", "pcloud"}

func (a *App) WizardProviders() []WizardProvider {
	out := make([]WizardProvider, 0, len(wizardOrder))
	for _, t := range wizardOrder {
		p := providerInfo(t)
		wp := WizardProvider{Type: t, Label: p.Label, Color: p.Color}
		if t == "drive" {
			// rclone's shared Drive client_id is being retired during 2026.
			wp.NeedsClientID = true
			wp.Note = "Google requiere tu propio client_id (el compartido de rclone deja de funcionar en 2026)."
			wp.GuideURL = "https://rclone.org/drive/#making-your-own-client-id"
		}
		out = append(out, wp)
	}
	return out
}

// pendingAuth holds the OAuth result between Authorize and CreateCloud so
// the token never travels to the frontend.
type pendingAuth struct {
	typ, clientID, clientSecret, token string
}

type authState struct {
	mu      sync.Mutex
	cancel  context.CancelFunc
	pending *pendingAuth
}

var authLinkRe = regexp.MustCompile(`http://127\.0\.0\.1:\d+/auth\S*`)

// parseAuthorizeToken extracts the token rclone prints between its paste markers.
func parseAuthorizeToken(out string) (string, error) {
	_, after, ok := strings.Cut(out, "--->")
	if !ok {
		return "", fmt.Errorf("rclone no devolvió un token")
	}
	tok, _, ok := strings.Cut(after, "<---End paste")
	tok = strings.TrimSpace(tok)
	if !ok || !strings.HasPrefix(tok, "{") {
		return "", fmt.Errorf("respuesta de rclone inesperada")
	}
	return tok, nil
}

// Authorize runs `rclone authorize`, which opens the browser for login and
// blocks until the user finishes. Emits "auth:link" with the login URL.
func (a *App) Authorize(typ, clientID, clientSecret string) error {
	clientID, clientSecret = strings.TrimSpace(clientID), strings.TrimSpace(clientSecret)
	if typ == "drive" && (clientID == "" || clientSecret == "") {
		return fmt.Errorf("Google Drive necesita client_id y client_secret")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.auth.mu.Lock()
	if a.auth.cancel != nil {
		a.auth.cancel() // only one login at a time: rclone uses a fixed port
	}
	a.auth.cancel, a.auth.pending = cancel, nil
	a.auth.mu.Unlock()
	defer cancel()

	args := []string{"authorize", typ}
	if clientID != "" {
		args = append(args, clientID, clientSecret)
	}
	cmd := exec.CommandContext(ctx, "rclone", args...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	var lastErr string
	sc := bufio.NewScanner(stderr)
	for sc.Scan() {
		line := sc.Text()
		if link := authLinkRe.FindString(line); link != "" {
			runtime.EventsEmit(a.ctx, "auth:link", link)
		}
		if strings.Contains(line, "ERROR") || strings.Contains(line, "CRITICAL") {
			lastErr = line
		}
	}
	if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("inicio de sesión cancelado")
		}
		if lastErr != "" {
			return fmt.Errorf("%s", lastErr)
		}
		return err
	}
	tok, err := parseAuthorizeToken(stdout.String())
	if err != nil {
		return err
	}
	a.auth.mu.Lock()
	a.auth.pending = &pendingAuth{typ, clientID, clientSecret, tok}
	a.auth.mu.Unlock()
	return nil
}

func (a *App) CancelAuthorize() {
	a.auth.mu.Lock()
	defer a.auth.mu.Unlock()
	if a.auth.cancel != nil {
		a.auth.cancel()
	}
	a.auth.pending = nil
}

var remoteNameRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,63}$`)

func validRemoteName(name string, existing []string) error {
	if !remoteNameRe.MatchString(name) {
		return fmt.Errorf("usa solo letras, números, _ . - (sin espacios)")
	}
	for _, e := range existing {
		if strings.EqualFold(e, name) {
			return fmt.Errorf("ya existe una nube llamada %q", e)
		}
	}
	return nil
}

func (a *App) remoteNames() ([]string, error) {
	var list struct {
		Remotes []string `json:"remotes"`
	}
	err := a.rc.Call(a.ctx, "config/listremotes", map[string]any{}, &list)
	return list.Remotes, err
}

// CheckName validates a new remote name; empty string means OK.
func (a *App) CheckName(name string) string {
	existing, err := a.remoteNames()
	if err != nil {
		return err.Error()
	}
	if err := validRemoteName(name, existing); err != nil {
		return err.Error()
	}
	return ""
}

// CreateCloud writes the remote to rclone.conf using the token from Authorize.
func (a *App) CreateCloud(name string) error {
	a.auth.mu.Lock()
	p := a.auth.pending
	a.auth.mu.Unlock()
	if p == nil {
		return fmt.Errorf("primero inicia sesión")
	}
	if msg := a.CheckName(name); msg != "" {
		return fmt.Errorf("%s", msg)
	}
	params := map[string]any{"token": p.token}
	if p.clientID != "" {
		params["client_id"], params["client_secret"] = p.clientID, p.clientSecret
	}
	if p.typ == "drive" {
		params["scope"] = "drive"
	}
	if err := a.rc.createRemote(a.ctx, name, p.typ, params); err != nil {
		// Don't leave a half-configured remote behind.
		_ = a.rc.Call(a.ctx, "config/delete", map[string]any{"name": name}, nil)
		return friendly(err)
	}
	a.auth.mu.Lock()
	a.auth.pending = nil
	a.auth.mu.Unlock()
	return nil
}

type configStep struct {
	State  string `json:"State"`
	Error  string `json:"Error"`
	Option *struct {
		Name       string `json:"Name"`
		Help       string `json:"Help"`
		DefaultStr string `json:"DefaultStr"`
		Required   bool   `json:"Required"`
	} `json:"Option"`
}

// createRemote drives rclone's config state machine, answering each question
// with its default except "replace the token?" which must stay no.
func (rc *RC) createRemote(ctx context.Context, name, typ string, params map[string]any) error {
	var step configStep
	opt := map[string]any{"nonInteractive": true}
	if err := rc.Call(ctx, "config/create", map[string]any{"name": name, "type": typ, "parameters": params, "opt": opt}, &step); err != nil {
		return err
	}
	for i := 0; step.State != ""; i++ {
		if step.Error != "" {
			return fmt.Errorf("%s", step.Error)
		}
		if i >= 15 || step.Option == nil {
			return fmt.Errorf("la configuración de %s pidió pasos inesperados", typ)
		}
		answer := step.Option.DefaultStr
		if step.Option.Name == "config_refresh_token" {
			answer = "false"
		}
		if answer == "" && step.Option.Required {
			return fmt.Errorf("rclone pide un dato que el asistente no conoce: %s", step.Option.Name)
		}
		next := configStep{}
		err := rc.Call(ctx, "config/update", map[string]any{
			"name": name, "parameters": map[string]any{},
			"opt": map[string]any{"nonInteractive": true, "continue": true, "state": step.State, "result": answer},
		}, &next)
		if err != nil {
			return err
		}
		step = next
	}
	if step.Error != "" {
		return fmt.Errorf("%s", step.Error)
	}
	return nil
}
