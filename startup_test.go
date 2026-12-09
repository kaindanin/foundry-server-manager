package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStartupSelectsOnlyMarkedDiscoveredInstances(t *testing.T) {
	root := t.TempDir()
	a := instance{path: filepath.Join(root, "Uno", "App"), chosen: "iniciar.bat"}
	b := instance{path: filepath.Join(root, "Dos", "App"), chosen: "iniciar.bat"}
	gone := instance{path: filepath.Join(root, "Tres", "App"), chosen: "iniciar.bat"}
	outside := instance{path: filepath.Join(filepath.Dir(root), "otra", "App"), chosen: "iniciar.bat"}
	cfg := settings{Root: root}
	result := scan{root: root, rows: []instance{a, b}}
	old, bad := planStartup(cfg, result)
	if len(old) != 0 || len(bad) != 0 {
		t.Fatal("legacy profile attempted an unsolicited startup")
	}
	cfg.autoStart(a.id(), true)
	cfg.autoStart(gone.id(), true)
	cfg.autoStart(outside.id(), true)
	q, warn := planStartup(cfg, result)
	if len(q) != 1 || q[a.id()] == nil || q[b.id()] != nil ||
		len(warn) != 1 || !strings.Contains(strings.ToLower(warn[0]), "tres") {
		t.Fatalf("unexpected queue/warnings: %v %v", q, warn)
	}
	cfg.autoStart(a.id(), false)
	q, _ = planStartup(cfg, result)
	if len(q) != 0 {
		t.Fatal("disabled server remained enabled")
	}
}

func TestStartupAttemptsObserveBackoffAndCeiling(t *testing.T) {
	now := time.Unix(100, 0)
	q := startupAttempt{}
	for i, delay := range []time.Duration{2 * time.Second, 5 * time.Second, 0} {
		if !q.due(now) {
			t.Fatalf("attempt %d not due", i+1)
		}
		q.begin(now)
		if q.due(now) || q.survived(now.Add(startupWindow-time.Nanosecond)) ||
			!q.survived(now.Add(startupWindow)) {
			t.Fatal("bad observation window")
		}
		final := q.failed(now)
		if final != (i == 2) {
			t.Fatalf("attempt %d final=%v", i+1, final)
		}
		if final {
			if q.due(now.Add(time.Hour)) {
				t.Fatal("more than three attempts")
			}
			break
		}
		if q.due(now.Add(delay - time.Nanosecond)) {
			t.Fatal("ignored backoff")
		}
		now = now.Add(delay)
	}
}

func TestStartupDiagnosticPreservesUsefulFailure(t *testing.T) {
	log := []byte("\x1b[31mError: EADDRINUSE\x1b[0m\r\nexit status 7\r\n")
	got := startupDiagnostic("Finalizó con error: exit status 7", log)
	if !strings.HasSuffix(got, "(Error: EADDRINUSE)") || strings.Contains(got, "\x1b") {
		t.Fatalf("diagnostic: %q", got)
	}
}
