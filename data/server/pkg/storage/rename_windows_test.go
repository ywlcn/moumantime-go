package storage

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func lockReplacement(t *testing.T, path string) syscall.Handle {
	t.Helper()
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestWindowsRenameTransientReader(t *testing.T) {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	init := func() *Role { return &Role{Account: "reader", Attributes: map[string]any{"1": 10}} }
	if _, err = s.LoadOrCreate("reader", init); err != nil {
		t.Fatal(err)
	}
	h := lockReplacement(t, s.file("reader"))
	probe := filepath.Join(s.dir, "probe.tmp")
	if err = os.WriteFile(probe, []byte("probe"), 0600); err != nil {
		syscall.CloseHandle(h)
		t.Fatal(err)
	}
	if err = os.Rename(probe, s.file("reader")); err == nil {
		syscall.CloseHandle(h)
		t.Fatal("unprotected rename unexpectedly succeeded")
	}
	done := make(chan struct{})
	go func() { defer close(done); time.Sleep(60 * time.Millisecond); syscall.CloseHandle(h) }()
	calls := 0
	_, err = s.Transaction("reader", init, func(r *Role) error { calls++; r.Set(1, 9); return nil })
	<-done
	if err != nil || calls != 1 {
		t.Fatalf("commit err=%v callback count=%d", err, calls)
	}
	r, err := s.LoadOrCreate("reader", init)
	if err != nil || r.Attributes["1"] != float64(9) {
		t.Fatalf("reopen=%+v err=%v", r, err)
	}
}

func TestWindowsRenamePersistentReaderPreservesFiles(t *testing.T) {
	dir := t.TempDir()
	old, target := filepath.Join(dir, "temp"), filepath.Join(dir, "target")
	for p, value := range map[string]string{old: "new", target: "old"} {
		if err := os.WriteFile(p, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	h := lockReplacement(t, target)
	defer syscall.CloseHandle(h)
	start := time.Now()
	if err := renameCommittedFile(old, target); err == nil {
		t.Fatal("permanent sharing denial swallowed")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("retry unbounded: %v", elapsed)
	}
	for p, value := range map[string]string{old: "new", target: "old"} {
		b, err := os.ReadFile(p)
		if err != nil || string(b) != value {
			t.Fatalf("file changed: %s %q %v", p, b, err)
		}
	}
}
