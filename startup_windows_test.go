package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAutomaticStartupWithRealWindowsJobs(t *testing.T) {
	root := t.TempDir()
	makeFixture := func(name, command string) instance {
		t.Helper()
		folder := filepath.Join(root, name, "App")
		if e := os.MkdirAll(folder, 0755); e != nil {
			t.Fatal(e)
		}
		a := instance{path: folder, chosen: "inicio de prueba.bat"}
		body := "@echo off\r\necho arrancado>>intentos.txt\r\n" + command + "\r\n"
		if e := os.WriteFile(a.fullPath(), []byte(body), 0644); e != nil {
			t.Fatal(e)
		}
		return a
	}
	good := makeFixture("Saludable", "%SystemRoot%\\System32\\ping.exe -n 25 127.0.0.1 >nul")
	short := makeFixture("Termina incluso con código cero", "exit /b 0")
	off := makeFixture("No marcado", "exit /b 0")
	cfg := settings{Root: root}
	cfg.autoStart(good.id(), true)
	cfg.autoStart(short.id(), true)
	m := &manager{config: cfg, runs: map[string]*run{}, exitNotes: map[string]string{}}
	defer func() {
		for _, r := range m.runs {
			_ = r.force()
			select {
			case <-r.done:
			case <-time.After(5 * time.Second):
			}
			closeRun(r)
		}
	}()
	sc := discover(root)
	if sc.err != nil || len(sc.rows) != 3 {
		t.Fatalf("test scan: %+v", sc)
	}
	m.instances = sc.rows
	m.planStartup(sc)
	now := time.Now()
	if !m.launchStartup(now) || m.runs[good.id()] == nil || m.runs[short.id()] == nil || m.runs[off.id()] != nil {
		t.Fatal("startup did not start precisely the two marked servers")
	}
	wait := func(f func() bool) {
		t.Helper()
		until := time.Now().Add(8 * time.Second)
		for time.Now().Before(until) {
			if f() {
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatal("test BAT did not reach expected state")
	}
	wait(func() bool {
		m.collectRuns(now)
		_, e := os.Stat(filepath.Join(good.path, "intentos.txt"))
		return m.runs[short.id()] == nil && e == nil
	})
	m.collectRuns(now.Add(startupWindow))
	if m.startup[good.id()] != nil || m.runs[good.id()] == nil {
		t.Fatal("a stable server should stay on without another attempt")
	}
	for i := 2; i <= 3; i++ {
		a := m.startup[short.id()]
		if a == nil || a.attempts != i-1 {
			t.Fatalf("expected retry %d: %+v", i, a)
		}
		at := a.next
		if m.launchStartup(at.Add(-time.Millisecond)) {
			t.Fatal("launched before backoff")
		}
		if !m.launchStartup(at) {
			t.Fatal("did not launch scheduled retry")
		}
		wait(func() bool { m.collectRuns(at); return m.runs[short.id()] == nil })
	}
	if len(m.startup) != 0 || len(m.startupWarnings) != 1 || !strings.Contains(m.startupWarnings[0], "3 intentos") {
		t.Fatalf("expected one final warning, got %v; %v", m.startup, m.startupWarnings)
	}
	b, e := os.ReadFile(filepath.Join(short.path, "intentos.txt"))
	if e != nil || strings.Count(string(b), "arrancado") != 3 {
		t.Fatalf("restart count incorrect: %q, %v", b, e)
	}
	if _, e = os.Stat(filepath.Join(off.path, "intentos.txt")); !os.IsNotExist(e) {
		t.Fatalf("unmarked BAT started: %v", e)
	}
	m.planStartup(sc)
	if m.launchStartup(now.Add(time.Hour)) {
		t.Fatal("rescan retriggered startup")
	}
}

func TestStartupProfilePersistsAndSurvivesRename(t *testing.T) {
	root := t.TempDir()
	oldDir := filepath.Join(root, "Uno")
	newDir := filepath.Join(root, "Nuevo")
	profile := filepath.Join(root, "perfil.json")
	base := []byte("{\"Root\":\"" + strings.ReplaceAll(root, "\\", "\\\\") + "\"}")
	if err := os.WriteFile(profile, base, 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := readSettings(profile)
	if err != nil || len(cfg.AutoStart) != 0 {
		t.Fatalf("legacy profile should read with no automatic starts: %+v; %v", cfg, err)
	}
	a := instance{path: filepath.Join(oldDir, "App"), chosen: "arranque.bat"}
	sibling := instance{path: filepath.Join(root, "Uno-Extra", "App"), chosen: "arranque.bat"}
	cfg.autoStart(a.id(), true)
	cfg.autoStart(sibling.id(), true)
	if !cfg.relocateAutoStart(oldDir, newDir) {
		t.Fatal("rename lost the mark")
	}
	dest := relocate(a, oldDir, newDir)
	if cfg.AutoStart[a.id()] || !cfg.AutoStart[dest.id()] || !cfg.AutoStart[sibling.id()] {
		t.Fatalf("marks after rename: %+v", cfg.AutoStart)
	}
	m := manager{config: cfg, configPath: profile}
	if err = m.save(); err != nil {
		t.Fatalf("could not update the existing profile: %v", err)
	}
	cfg, err = readSettings(profile)
	if err != nil || !cfg.AutoStart[dest.id()] || cfg.Root != root {
		t.Fatalf("mark did not persist: %+v; %v", cfg, err)
	}
}
