package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Default Google Drive OAuth client, set at build time by scripts/build.sh,
// which generates the untracked zz_drive_client.go from drive-client.env.
//
// Google treats desktop-app secrets as non-confidential, so shipping it in
// the binary is allowed; it is kept out of the repo only to avoid abuse.
var defaultDriveClientID, defaultDriveClientSecret string

// driveClient picks the user's own client when both fields are filled,
// else the built-in one.
func driveClient(id, secret string) (string, string, error) {
	if id != "" && secret != "" {
		return id, secret, nil
	}
	if id != "" || secret != "" {
		return "", "", fmt.Errorf("escribe client_id y client_secret, o deja ambos vacíos")
	}
	if defaultDriveClientID == "" {
		return "", "", fmt.Errorf("Google Drive necesita client_id y client_secret")
	}
	return defaultDriveClientID, defaultDriveClientSecret, nil
}

// WizardProvider is a provider the add-cloud wizard can set up via OAuth.
type WizardProvider struct {
	Type          string `json:"type"`
	Label         string `json:"label"`
	Color         string `json:"color"`
	NeedsClientID bool   `json:"needsClientId"`
	// HasDefaultClient: a built-in client exists; own client_id is optional.
	HasDefaultClient bool   `json:"hasDefaultClient"`
	Note             string `json:"note"`
	GuideURL         string `json:"guideUrl"`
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
			wp.HasDefaultClient = defaultDriveClientID != ""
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

// Authorize runs the browser login for the wizard and keeps the token in Go.
func (a *App) Authorize(typ, clientID, clientSecret string) error {
	clientID, clientSecret = strings.TrimSpace(clientID), strings.TrimSpace(clientSecret)
	if typ == "drive" {
		var err error
		if clientID, clientSecret, err = driveClient(clientID, clientSecret); err != nil {
			return err
		}
	}
	tok, err := a.runAuthorize(typ, clientID, clientSecret)
	if err != nil {
		return err
	}
	a.auth.mu.Lock()
	a.auth.pending = &pendingAuth{typ, clientID, clientSecret, tok}
	a.auth.mu.Unlock()
	return nil
}

// runAuthorize runs `rclone authorize`, which opens the browser for login and
// blocks until the user finishes. Emits "auth:link" with the login URL.
func (a *App) runAuthorize(typ, clientID, clientSecret string) (string, error) {
	// A login the user abandons (e.g. an admin-consent wall) would otherwise
	// hold rclone's fixed port forever.
	ctx, cancel := context.WithTimeout(a.ctx, authTimeout)
	a.auth.mu.Lock()
	if a.auth.cancel != nil {
		a.auth.cancel() // only one login at a time: rclone uses a fixed port
	}
	a.auth.cancel, a.auth.pending = cancel, nil
	a.auth.mu.Unlock()
	defer cancel()

	bin, err := rclonePath(ctx)
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, bin, authorizeArgs(typ, clientID, clientSecret)...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", err
	}
	var lastErr string
	sc := bufio.NewScanner(stderr)
	for sc.Scan() {
		line := sc.Text()
		if link := authLinkRe.FindString(line); link != "" {
			runtime.EventsEmit(a.ctx, "auth:link", link)
		}
		if strings.Contains(line, "ERROR") || strings.Contains(line, "CRITICAL") || strings.HasPrefix(line, "Error:") {
			lastErr = line
		}
	}
	if err := cmd.Wait(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("se agotó el tiempo para iniciar sesión; inténtalo de nuevo")
		}
		if ctx.Err() != nil {
			return "", fmt.Errorf("inicio de sesión cancelado")
		}
		if strings.Contains(lastErr, "address already in use") {
			return "", fmt.Errorf("otro inicio de sesión de rclone sigue abierto (puerto 53682); ciérralo e inténtalo de nuevo")
		}
		if lastErr != "" {
			return "", fmt.Errorf("%s", lastErr)
		}
		return "", err
	}
	return parseAuthorizeToken(stdout.String())
}

const authTimeout = 5 * time.Minute

// remoteOptions are extra rclone options per provider, used both when
// authorizing (so the requested scopes match) and in the saved remote.
var remoteOptions = map[string]map[string]string{
	// Sites.Read.All needs admin consent in most work/school tenants and is
	// only used to browse SharePoint sites, which the wizard never does.
	"onedrive": {"disable_site_permission": "true"},
}

func authorizeArgs(typ, clientID, clientSecret string) []string {
	args := []string{"authorize", typ}
	if clientID != "" {
		return append(args, clientID, clientSecret)
	}
	if opts, ok := remoteOptions[typ]; ok {
		b, _ := json.Marshal(opts)
		args = append(args, base64.RawURLEncoding.EncodeToString(b))
	}
	return args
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
	for k, v := range remoteOptions[p.typ] {
		params[k] = v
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

func (rc *RC) createRemote(ctx context.Context, name, typ string, params map[string]any) error {
	var step configStep
	opt := map[string]any{"nonInteractive": true}
	if err := rc.Call(ctx, "config/create", map[string]any{"name": name, "type": typ, "parameters": params, "opt": opt}, &step); err != nil {
		return err
	}
	return rc.finishConfig(ctx, name, typ, step)
}

// updateToken stores a fresh token on an existing remote.
func (rc *RC) updateToken(ctx context.Context, name, typ, token string) error {
	var step configStep
	opt := map[string]any{"nonInteractive": true}
	if err := rc.Call(ctx, "config/update", map[string]any{"name": name, "parameters": map[string]any{"token": token}, "opt": opt}, &step); err != nil {
		return err
	}
	return rc.finishConfig(ctx, name, typ, step)
}

// finishConfig drives rclone's config state machine, answering each question
// with its default except "replace the token?" which must stay no.
func (rc *RC) finishConfig(ctx context.Context, name, typ string, step configStep) error {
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

// Reconnect signs in again for an existing cloud (expired or revoked session),
// keeping its name, client_id and mount settings.
func (a *App) Reconnect(name string) error {
	// config/get also returns the old token; it never leaves this function.
	var cfg struct {
		Type         string `json:"type"`
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}
	if err := a.rc.Call(a.ctx, "config/get", map[string]any{"name": name}, &cfg); err != nil {
		return err
	}
	if cfg.Type == "" {
		return fmt.Errorf("no existe la nube %q", name)
	}
	tok, err := a.runAuthorize(cfg.Type, cfg.ClientID, cfg.ClientSecret)
	if err != nil {
		return err
	}
	if err := a.rc.updateToken(a.ctx, name, cfg.Type, tok); err != nil {
		return friendly(err)
	}
	// rcd caches the backend with the old token; drop it.
	_ = a.rc.Call(a.ctx, "fscache/clear", map[string]any{}, nil)
	mounted, err := a.rc.mounted(a.ctx)
	if err != nil {
		return err
	}
	mp, ok := mounted[name]
	if !ok {
		return nil
	}
	// Remount so the mount picks up the new token. Pending uploads stay in
	// the VFS cache and resume on mount, so no safeUnmount check here.
	if err := a.rc.Call(a.ctx, "mount/unmount", map[string]any{"mountPoint": mp}, nil); err != nil {
		return err
	}
	return friendly(a.rc.mount(a.ctx, name, a.store.Get(name)))
}
