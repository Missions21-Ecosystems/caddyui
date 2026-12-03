package handlers

import (
	"caddyui/internal/caddy"
	"caddyui/internal/persist"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// fakeCaddy is a minimal stand-in for Caddy's admin API: /load replaces the
// config, /config/ returns it, and /config/<path> writes succeed.
type fakeCaddy struct {
	mu  sync.Mutex
	cfg string
}

func (f *fakeCaddy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/load":
		b, _ := io.ReadAll(r.Body)
		f.cfg = string(b)
	case r.Method == http.MethodGet && r.URL.Path == "/config/":
		io.WriteString(w, f.cfg)
	case strings.HasPrefix(r.URL.Path, "/config/"):
		// Route edits: pretend the running config changed.
		f.cfg = `{"apps":{"http":{"servers":{"srv0":{"routes":[{"edited":true}]}}}}}`
	default:
		http.NotFound(w, r)
	}
}

func newTestHandler(t *testing.T, persistPath string) (*Handler, *fakeCaddy) {
	t.Helper()
	fc := &fakeCaddy{cfg: "null"}
	srv := httptest.NewServer(fc)
	t.Cleanup(srv.Close)
	return New(caddy.New(srv.URL), persist.New(persistPath)), fc
}

// datastarPost sends signals the way the Datastar front end does.
func datastarPost(h http.HandlerFunc, signals string) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(signals))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Datastar-Request", "true")
	h(httptest.NewRecorder(), req)
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return string(b)
}

func TestConfigLoadPersistsRunningConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "caddy.json")
	h, _ := newTestHandler(t, path)

	datastarPost(h.ConfigLoadAction, `{"streamid":"s","configjson":"{\"apps\":{\"http\":{\"servers\":{\"srv0\":{\"listen\":[\":443\"]}}}}}"}`)

	got := readFile(t, path)
	if !strings.Contains(got, `":443"`) {
		t.Fatalf("persisted file does not hold the loaded config:\n%s", got)
	}
	// LoadConfig injects the admin listener; persisting the *running* config
	// (not the submitted text) keeps it, so CaddyUI can reach Caddy after a reboot.
	if !strings.Contains(got, `0.0.0.0:2019`) {
		t.Fatalf("persisted file lost the admin listener:\n%s", got)
	}
}

func TestMergePersistsRunningConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "caddy.json")
	h, fc := newTestHandler(t, path)
	fc.cfg = `{"apps":{"http":{"servers":{"srv0":{"routes":[{"match":[{"host":["a.example"]}]}]}}}}}`

	datastarPost(h.AdaptMergeAction, `{"streamid":"s","configjson":"{\"apps\":{\"http\":{\"servers\":{\"srv0\":{\"routes\":[{\"match\":[{\"host\":[\"b.example\"]}]}]}}}}}"}`)

	got := readFile(t, path)
	if !strings.Contains(got, `a.example`) || !strings.Contains(got, `b.example`) {
		t.Fatalf("persisted file is not the merged config:\n%s", got)
	}
}

func TestRouteSaveAndDeletePersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "caddy.json")
	h, _ := newTestHandler(t, path)

	datastarPost(h.RouteSaveAction, `{"streamid":"s","editserver":"srv0","editrouteindex":"0","routejson":"{}"}`)
	if got := readFile(t, path); !strings.Contains(got, `"edited": true`) {
		t.Fatalf("route save not persisted:\n%s", got)
	}

	os.Remove(path)
	datastarPost(h.RouteDeleteAction, `{"streamid":"s","editserver":"srv0","editrouteindex":"0"}`)
	if got := readFile(t, path); !strings.Contains(got, `"edited": true`) {
		t.Fatalf("route delete not persisted:\n%s", got)
	}
}

func TestPersistDisabledWritesNothing(t *testing.T) {
	dir := t.TempDir()
	h, _ := newTestHandler(t, "")

	datastarPost(h.ConfigLoadAction, `{"streamid":"s","configjson":"{\"apps\":{}}"}`)

	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatalf("expected no files with persistence off, got %d", len(entries))
	}
}

func TestFailedLoadDoesNotPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "caddy.json")
	h, _ := newTestHandler(t, path)

	datastarPost(h.ConfigLoadAction, `{"streamid":"s","configjson":"{not json"}`)

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("invalid load should not write %s (err=%v)", path, err)
	}
}

func TestManualPersistAction(t *testing.T) {
	path := filepath.Join(t.TempDir(), "caddy.json")
	h, fc := newTestHandler(t, path)
	fc.cfg = `{"apps":{"http":{"servers":{"srv0":{}}}}}`

	datastarPost(h.ConfigPersistAction, `{"streamid":"s"}`)

	if got := readFile(t, path); !strings.Contains(got, `"srv0"`) {
		t.Fatalf("manual save did not write the running config:\n%s", got)
	}
}
