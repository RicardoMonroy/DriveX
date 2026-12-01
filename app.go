package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type App struct {
	ctx   context.Context
	rc    *RC
	store *Store
	auth  authState

	withTray bool
	trayEnd  func()
}

func NewApp() *App {
	return &App{rc: NewRC(defaultSocket()), store: LoadStore()}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if a.withTray {
		a.trayEnd = a.startTray()
	}
}

func (a *App) shutdown(ctx context.Context) {
	if a.trayEnd != nil {
		a.trayEnd()
	}
}

// Quota fields are pointers: providers that don't report a value send nothing.
type Quota struct {
	Total   *int64 `json:"total"`
	Used    *int64 `json:"used"`
	Free    *int64 `json:"free"`
	Trashed *int64 `json:"trashed"`
}

type Cloud struct {
	Name     string      `json:"name"`
	Type     string      `json:"type"`
	Provider Provider    `json:"provider"`
	Quota    *Quota      `json:"quota"`
	Error    string      `json:"error"`
	HelpURL  string      `json:"helpUrl"`
	Mount    MountStatus `json:"mount"`
	// NeedsReconnect: the provider rejected the saved login.
	NeedsReconnect bool `json:"needsReconnect"`
}

// Clouds lists the configured rclone remotes with their quota.
func (a *App) Clouds() ([]Cloud, error) {
	ctx := a.ctx
	if err := a.rc.EnsureDaemon(ctx); err != nil {
		return nil, err
	}
	var list struct {
		Remotes []string `json:"remotes"`
	}
	if err := a.rc.Call(ctx, "config/listremotes", map[string]any{}, &list); err != nil {
		return nil, err
	}
	sort.Strings(list.Remotes)
	mounted, err := a.rc.mounted(ctx)
	if err != nil {
		return nil, err
	}

	clouds := make([]Cloud, len(list.Remotes))
	var wg sync.WaitGroup
	for i, name := range list.Remotes {
		wg.Add(1)
		go func(c *Cloud, name string) {
			defer wg.Done()
			c.Name = name
			// config/get also returns the token; only the type leaves this function.
			var cfg struct {
				Type string `json:"type"`
			}
			if err := a.rc.Call(ctx, "config/get", map[string]any{"name": name}, &cfg); err == nil {
				c.Type = cfg.Type
			}
			c.Provider = providerInfo(c.Type)
			c.Mount = a.status(name, mounted)
			qctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()
			var q Quota
			if err := a.rc.Call(qctx, "operations/about", map[string]any{"fs": name + ":"}, &q); err != nil {
				c.Error, c.HelpURL = friendlyError(err.Error())
				c.NeedsReconnect = isAuthError(err.Error())
				return
			}
			c.Quota = &q
		}(&clouds[i], name)
	}
	wg.Wait()
	return clouds, nil
}

func (a *App) OpenURL(url string) {
	runtime.BrowserOpenURL(a.ctx, url)
}

// friendlyError keeps the first line of an rclone/API error and pulls out a
// console link when Google says the API must be enabled.
func friendlyError(msg string) (string, string) {
	if isAuthError(msg) {
		return "La sesión venció o fue revocada. Usa «Reconectar» para iniciar sesión de nuevo.", ""
	}
	first, _, _ := strings.Cut(msg, "\n")
	url := ""
	if i := strings.Index(first, "https://console.developers.google.com/"); i >= 0 {
		url, _, _ = strings.Cut(first[i:], " ")
		return "La API de Google Drive no está habilitada en tu proyecto de Google Cloud (client_id propio).", url
	}
	return first, url
}

func (a *App) status(name string, mounted map[string]string) MountStatus {
	s := MountStatus{MountCfg: a.store.Get(name)}
	if mp, ok := mounted[name]; ok {
		s.Mounted, s.MountPoint = true, mp
		s.Cache, _ = a.rc.cacheStats(a.ctx, name)
	}
	return s
}

// MountStatuses is the cheap poll the UI runs every few seconds (no quota calls).
func (a *App) MountStatuses() (map[string]MountStatus, error) {
	mounted, err := a.rc.mounted(a.ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]MountStatus{}
	for name := range mounted {
		out[name] = a.status(name, mounted)
	}
	return out, nil
}

// friendly trims rclone's multi-line API errors for the UI.
func friendly(err error) error {
	if err == nil {
		return nil
	}
	msg, _ := friendlyError(err.Error())
	return errors.New(msg)
}

func (a *App) Mount(name string) error {
	if err := a.rc.mount(a.ctx, name, a.store.Get(name)); err != nil {
		return friendly(err)
	}
	return a.store.Update(name, func(c *MountCfg) { c.AutoMount = true })
}

func (a *App) Unmount(name string) error {
	if _, err := a.rc.safeUnmount(a.ctx, name, a.store.Get(name).MountPoint); err != nil {
		return err
	}
	return a.store.Update(name, func(c *MountCfg) { c.AutoMount = false })
}

// FreeSpace drops every cached file of a remote: unmount, delete cache, mount again.
func (a *App) FreeSpace(name string) error {
	cfg := a.store.Get(name)
	cs, err := a.rc.safeUnmount(a.ctx, name, cfg.MountPoint)
	if err != nil {
		return err
	}
	root := cacheDir()
	err = removeCache(root, cs.Path)
	if err == nil {
		err = removeCache(root, cs.PathMeta)
	}
	if merr := a.rc.mount(a.ctx, name, cfg); merr != nil && err == nil {
		err = merr
	}
	return friendly(err)
}

// SetCacheLimit saves the limit; a mounted remote is remounted to apply it.
func (a *App) SetCacheLimit(name string, gb int) error {
	if gb < 1 {
		return fmt.Errorf("límite inválido")
	}
	if err := a.store.Update(name, func(c *MountCfg) { c.CacheGB = gb }); err != nil {
		return err
	}
	mounted, err := a.rc.mounted(a.ctx)
	if err != nil {
		return err
	}
	if _, ok := mounted[name]; !ok {
		return nil
	}
	if _, err := a.rc.safeUnmount(a.ctx, name, a.store.Get(name).MountPoint); err != nil {
		return fmt.Errorf("guardado; se aplicará al volver a montar (%v)", err)
	}
	return friendly(a.rc.mount(a.ctx, name, a.store.Get(name)))
}

func (a *App) OpenFolder(name string) error {
	return exec.Command("xdg-open", a.store.Get(name).MountPoint).Start()
}

// isAuthError spots OAuth refresh failures: expired/revoked tokens on Google
// (invalid_grant) and Microsoft (AADSTS700082, AADSTS70008), and 401s.
func isAuthError(msg string) bool {
	m := strings.ToLower(msg)
	for _, k := range []string{"invalid_grant", "token has been expired or revoked", "aadsts700082", "aadsts70008", "couldn't fetch token", "401 unauthorized", "invalid_token"} {
		if strings.Contains(m, k) {
			return true
		}
	}
	return false
}
