package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Mirrors the production dispatcher so launch starts this executable as its helper.
func TestMain(m *testing.M) {
	if len(os.Args) == 4 && os.Args[1] == "--serve" {
		os.Exit(serve(os.Args[2], os.Args[3]))
	}
	os.Exit(m.Run())
}

func TestWindowsHiddenJobAndForce(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "D&D5e", "App")
	if e := os.MkdirAll(folder, 0755); e != nil {
		t.Fatal(e)
	}
	body := "@echo off\r\necho FOUNDRY_JOB_READY\r\n%SystemRoot%\\System32\\ping.exe -n 30 127.0.0.1 >nul\r\n"
	if e := os.WriteFile(filepath.Join(folder, "Arranque de prueba.bat"), []byte(body), 0644); e != nil {
		t.Fatal(e)
	}
	r, e := launch(folder, "Arranque de prueba.bat")
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = r.force(); closeRun(r) }()
	deadline := time.Now().Add(8 * time.Second)
	seen := false
	for time.Now().Before(deadline) {
		b, _ := r.log.read(0)
		if strings.Contains(string(b), "FOUNDRY_JOB_READY") {
			if n, e := r.active(); e != nil || n < 2 {
				t.Fatalf("expected helper and cmd in the job, got %d (%v)", n, e)
			}
			seen = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !seen {
		b, _ := r.log.read(0)
		t.Fatalf("no output: %s", b)
	}
	if e := r.force(); e != nil {
		t.Fatal(e)
	}
	select {
	case <-r.done:
	case <-time.After(5 * time.Second):
		t.Fatal("helper still running after force")
	}
	if n, e := r.active(); e != nil || n != 0 {
		t.Fatalf("job still active: %d (%v)", n, e)
	}
}

func TestWindowsRenameDoesNotReplace(t *testing.T) {
	parent := t.TempDir()
	a, b := filepath.Join(parent, "A"), filepath.Join(parent, "B")
	if e := os.Mkdir(a, 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.Mkdir(b, 0755); e != nil {
		t.Fatal(e)
	}
	if e := renameFolder(a, b); e == nil {
		t.Fatal("target overwritten")
	}
	if _, e := os.Stat(a); e != nil {
		t.Fatal(e)
	}
	if e := renameFolder(a, filepath.Join(parent, "C")); e != nil {
		t.Fatal(e)
	}
}
