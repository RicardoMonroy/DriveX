package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// MountCfg is what the user chose for one remote; persisted in settings.json.
type MountCfg struct {
	MountPoint string `json:"mountPoint"`
	CacheGB    int    `json:"cacheGB"`
	AutoMount  bool   `json:"autoMount"`
}

type Settings struct {
	Mounts    map[string]*MountCfg `json:"mounts"`
	Autostart *bool                `json:"autostart,omitempty"` // nil = never chosen
}

type Store struct {
	mu   sync.Mutex
	path string
	s    Settings
}

func configDir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = filepath.Join(os.Getenv("HOME"), ".config")
	}
	return filepath.Join(d, "drivex")
}

func cacheDir() string {
	d, err := os.UserCacheDir()
	if err != nil {
		d = filepath.Join(os.Getenv("HOME"), ".cache")
	}
	return filepath.Join(d, "drivex")
}

func LoadStore() *Store {
	st := &Store{path: filepath.Join(configDir(), "settings.json")}
	if b, err := os.ReadFile(st.path); err == nil {
		_ = json.Unmarshal(b, &st.s)
	}
	if st.s.Mounts == nil {
		st.s.Mounts = map[string]*MountCfg{}
	}
	return st
}

// Get returns a copy of the remote's config, filling defaults.
func (st *Store) Get(name string) MountCfg {
	st.mu.Lock()
	defer st.mu.Unlock()
	if c, ok := st.s.Mounts[name]; ok {
		return *c
	}
	home, _ := os.UserHomeDir()
	return MountCfg{MountPoint: filepath.Join(home, "Nubes", name), CacheGB: 10}
}

func (st *Store) Update(name string, f func(*MountCfg)) error {
	c := st.Get(name)
	f(&c)
	st.mu.Lock()
	defer st.mu.Unlock()
	st.s.Mounts[name] = &c
	return st.save()
}

func (st *Store) Autostart() *bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.s.Autostart
}

func (st *Store) SetAutostart(on bool) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.s.Autostart = &on
	return st.save()
}

// save writes settings.json; caller holds st.mu.
func (st *Store) save() error {
	b, err := json.MarshalIndent(st.s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(st.path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(st.path, b, 0o644)
}

func (st *Store) AutoMounts() []string {
	st.mu.Lock()
	defer st.mu.Unlock()
	var out []string
	for n, c := range st.s.Mounts {
		if c.AutoMount {
			out = append(out, n)
		}
	}
	return out
}

type CacheStats struct {
	BytesUsed         int64  `json:"bytesUsed"`
	Files             int64  `json:"files"`
	UploadsQueued     int64  `json:"uploadsQueued"`
	UploadsInProgress int64  `json:"uploadsInProgress"`
	ErroredFiles      int64  `json:"erroredFiles"`
	OutOfSpace        bool   `json:"outOfSpace"`
	Path              string `json:"path"`
	PathMeta          string `json:"pathMeta"`
}

func (c CacheStats) Pending() int64 { return c.UploadsQueued + c.UploadsInProgress }

type MountStatus struct {
	MountCfg
	Mounted bool        `json:"mounted"`
	Cache   *CacheStats `json:"cache"`
}

func fsName(remote string) string { return remote + ":" }

func (rc *RC) mounted(ctx context.Context) (map[string]string, error) {
	var r struct {
		MountPoints []struct {
			Fs         string `json:"Fs"`
			MountPoint string `json:"MountPoint"`
		} `json:"mountPoints"`
	}
	if err := rc.Call(ctx, "mount/listmounts", map[string]any{}, &r); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, m := range r.MountPoints {
		out[strings.TrimSuffix(m.Fs, ":")] = m.MountPoint
	}
	return out, nil
}

func (rc *RC) cacheStats(ctx context.Context, remote string) (*CacheStats, error) {
	var r struct {
		DiskCache *CacheStats `json:"diskCache"`
	}
	if err := rc.Call(ctx, "vfs/stats", map[string]any{"fs": fsName(remote)}, &r); err != nil {
		return nil, err
	}
	if r.DiskCache == nil {
		return nil, fmt.Errorf("sin caché de disco para %s", remote)
	}
	return r.DiskCache, nil
}

func (rc *RC) mount(ctx context.Context, remote string, c MountCfg) error {
	if err := os.MkdirAll(c.MountPoint, 0o755); err != nil {
		return err
	}
	return rc.Call(ctx, "mount/mount", map[string]any{
		"fs":         fsName(remote),
		"mountPoint": c.MountPoint,
		"vfsOpt": map[string]any{
			"CacheMode":    "full",
			"CacheMaxSize": fmt.Sprintf("%dG", c.CacheGB),
			"CacheMaxAge":  "720h",
		},
	}, nil)
}

// safeUnmount refuses while uploads are pending: unmounting then leaves
// unsynced files only in the local cache.
// It checks twice because FUSE closes files asynchronously: a just-written
// file may not be queued yet on the first look.
func (rc *RC) safeUnmount(ctx context.Context, remote, mountPoint string) (*CacheStats, error) {
	var cs *CacheStats
	for i := 0; i < 2; i++ {
		if i > 0 {
			time.Sleep(1500 * time.Millisecond)
		}
		var err error
		if cs, err = rc.cacheStats(ctx, remote); err != nil {
			return nil, err
		}
		if n := cs.Pending(); n > 0 {
			return nil, fmt.Errorf("hay %d archivo(s) pendientes de subir; espera a que terminen", n)
		}
	}
	return cs, rc.Call(ctx, "mount/unmount", map[string]any{"mountPoint": mountPoint}, nil)
}

// removeCache deletes a VFS cache dir only if it sits inside DriveX's cache root.
func removeCache(root, dir string) error {
	if dir == "" {
		return nil
	}
	rel, err := filepath.Rel(root, filepath.Clean(dir))
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return fmt.Errorf("ruta de caché inesperada: %s", dir)
	}
	return os.RemoveAll(dir)
}

// RemountAll mounts every remote marked AutoMount that is not mounted yet.
func (rc *RC) RemountAll(ctx context.Context, st *Store) error {
	cur, err := rc.mounted(ctx)
	if err != nil {
		return err
	}
	var errs []string
	for _, name := range st.AutoMounts() {
		if _, ok := cur[name]; ok {
			continue
		}
		if err := rc.mount(ctx, name, st.Get(name)); err != nil {
			errs = append(errs, name+": "+err.Error())
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}
