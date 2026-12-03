// Package persist saves Caddy's running JSON config to disk so it survives a
// Caddy restart or host reboot. Changes made through the admin API live only
// in memory; Caddy reloads its --config file on start, so that file must be
// kept in step with what CaddyUI loads.
package persist

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Store writes the config to a single file. A Store with an empty path is
// disabled and every call is a no-op.
type Store struct {
	path string

	mu        sync.Mutex
	lastSaved time.Time
	lastErr   string
}

// Status reports the outcome of the most recent save.
type Status struct {
	Enabled   bool
	Path      string
	LastSaved time.Time
	LastError string
}

func New(path string) *Store { return &Store{path: path} }

func (s *Store) Enabled() bool { return s != nil && s.path != "" }

func (s *Store) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

func (s *Store) Status() Status {
	if !s.Enabled() {
		return Status{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return Status{Enabled: true, Path: s.path, LastSaved: s.lastSaved, LastError: s.lastErr}
}

// Save pretty-prints raw and atomically replaces the file with it. The file
// being replaced is kept as <path>.prev. An empty or invalid config is
// refused so a bad state can never become the boot config.
func (s *Store) Save(raw json.RawMessage) error {
	if !s.Enabled() {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	err := s.save(raw)
	if err != nil {
		s.lastErr = err.Error()
		return err
	}
	s.lastErr = ""
	s.lastSaved = time.Now()
	return nil
}

func (s *Store) save(raw json.RawMessage) error {
	trimmed := bytes.TrimSpace(raw)
	if bytes.Equal(trimmed, []byte("null")) || bytes.Equal(trimmed, []byte("{}")) || len(trimmed) == 0 {
		return errors.New("refusing to persist an empty config")
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, trimmed, "", "  "); err != nil {
		return fmt.Errorf("invalid config JSON: %w", err)
	}
	buf.WriteByte('\n')

	dir := filepath.Dir(s.path)
	tmp, err := os.CreateTemp(dir, ".caddyui-persist-*")
	if err != nil {
		return fmt.Errorf("create temp file in %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op once renamed

	if _, err := tmp.Write(buf.Bytes()); err != nil {
		tmp.Close()
		return fmt.Errorf("write %s: %w", tmpName, err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	if old, err := os.ReadFile(s.path); err == nil {
		if err := os.WriteFile(s.path+".prev", old, 0o644); err != nil {
			return fmt.Errorf("back up previous config: %w", err)
		}
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("replace %s: %w (mount the directory, not the single file)", s.path, err)
	}
	return nil
}
