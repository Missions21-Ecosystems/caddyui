package persist

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDisabledStoreIsNoop(t *testing.T) {
	s := New("")
	if s.Enabled() {
		t.Fatal("empty path should be disabled")
	}
	if err := s.Save([]byte(`{}`)); err != nil {
		t.Fatalf("disabled Save should be a no-op, got %v", err)
	}
}

func TestSaveWritesPrettyJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "caddy.json")
	s := New(path)

	if err := s.Save([]byte(`{"apps":{"http":{}}}`)); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"apps\": {\n    \"http\": {}\n  }\n}\n"
	if string(got) != want {
		t.Fatalf("file = %q, want %q", got, want)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("mode = %v, want 0644 so the caddy user can read it", info.Mode().Perm())
	}
	st := s.Status()
	if st.LastSaved.IsZero() || st.LastError != "" {
		t.Fatalf("status after success = %+v", st)
	}
}

func TestSaveKeepsPreviousCopy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "caddy.json")
	s := New(path)
	if err := s.Save([]byte(`{"v":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.Save([]byte(`{"v":2}`)); err != nil {
		t.Fatal(err)
	}
	prev, err := os.ReadFile(path + ".prev")
	if err != nil {
		t.Fatalf("expected %s.prev: %v", path, err)
	}
	if !strings.Contains(string(prev), `"v": 1`) {
		t.Fatalf(".prev = %s, want the first config", prev)
	}
	cur, _ := os.ReadFile(path)
	if !strings.Contains(string(cur), `"v": 2`) {
		t.Fatalf("current = %s, want the second config", cur)
	}
}

func TestSaveRejectsInvalidJSONAndKeepsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "caddy.json")
	s := New(path)
	if err := s.Save([]byte(`{"v":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.Save([]byte(`{not json`)); err == nil {
		t.Fatal("expected an error for invalid JSON")
	}
	cur, _ := os.ReadFile(path)
	if !strings.Contains(string(cur), `"v": 1`) {
		t.Fatalf("good file was clobbered: %s", cur)
	}
	if s.Status().LastError == "" {
		t.Fatal("status should record the error")
	}
}

func TestSaveRefusesEmptyConfig(t *testing.T) {
	// Caddy returns `null` for an empty config; persisting that would make the
	// next boot come up with no sites at all.
	path := filepath.Join(t.TempDir(), "caddy.json")
	s := New(path)
	if err := s.Save([]byte(`{"v":1}`)); err != nil {
		t.Fatal(err)
	}
	for _, empty := range []string{`null`, `{}`, "null\n"} {
		if err := s.Save([]byte(empty)); err == nil {
			t.Fatalf("expected refusal for %q", empty)
		}
	}
	cur, _ := os.ReadFile(path)
	if !strings.Contains(string(cur), `"v": 1`) {
		t.Fatalf("good file was clobbered: %s", cur)
	}
}

func TestSaveLeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	s := New(filepath.Join(dir, "caddy.json"))
	for i := 0; i < 3; i++ {
		if err := s.Save([]byte(`{"v":1}`)); err != nil {
			t.Fatal(err)
		}
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.Name() != "caddy.json" && e.Name() != "caddy.json.prev" {
			t.Fatalf("unexpected leftover file %s", e.Name())
		}
	}
}
