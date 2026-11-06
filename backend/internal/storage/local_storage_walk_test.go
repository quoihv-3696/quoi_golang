package storage_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
)

func TestWalkListsFilesIncludingTemp(t *testing.T) {
	dir := t.TempDir()
	s, err := storage.NewLocal(dir, 1024)
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"2026/01/a.pdf", "2026/02/.upload-123", "b.png"} {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := map[string]bool{}
	err = s.Walk(func(rel string, modTime time.Time, isTemp bool) error {
		if modTime.IsZero() {
			t.Errorf("%s thiếu mtime", rel)
		}
		got[rel] = isTemp
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"2026/01/a.pdf": false, "2026/02/.upload-123": true, "b.png": false}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if g, ok := got[k]; !ok || g != v {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestWalkStopsOnCallbackError(t *testing.T) {
	dir := t.TempDir()
	s, err := storage.NewLocal(dir, 1024)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	if err := s.Walk(func(string, time.Time, bool) error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v, muốn boom", err)
	}
}
