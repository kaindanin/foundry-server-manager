package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const maxStartupAttempts = 3

// A process must survive the startup window. This does not claim that its HTTP
// endpoint is ready; the manager only knows about the server's own Windows Job.
const startupWindow = 10 * time.Second

type startupAttempt struct {
	server   instance
	attempts int
	next     time.Time
	stableAt time.Time
	active   bool
}

type startupQueue map[string]*startupAttempt

// Build the queue once, from the first scan. Never execute a path simply because
// it is present in the profile: only an actual, discovered BAT may start.
func planStartup(c settings, result scan) (startupQueue, []string) {
	q := make(startupQueue)
	seen := make(map[string]bool)
	if result.err == nil {
		for _, a := range result.rows {
			if k := a.id(); c.AutoStart[k] {
				seen[k] = true
				q[k] = &startupAttempt{server: a}
			}
		}
	}
	var missing []string
	for k, on := range c.AutoStart {
		if !on || seen[k] || !within(key(c.Root), k) {
			continue
		}
		rel, err := filepath.Rel(key(c.Root), k)
		if err != nil {
			rel = k
		}
		reason := "no se encontró el archivo .bat"
		if result.err != nil {
			reason = "no se pudo leer la carpeta de servidores"
		}
		missing = append(missing, rel+": "+reason)
	}
	sort.Strings(missing)
	return q, missing
}

func (a *startupAttempt) due(now time.Time) bool {
	return !a.active && a.attempts < maxStartupAttempts && !now.Before(a.next)
}

func (a *startupAttempt) begin(now time.Time) {
	a.attempts++
	a.active = true
	a.stableAt = now.Add(startupWindow)
}

func (a *startupAttempt) survived(now time.Time) bool {
	return a.active && !now.Before(a.stableAt)
}

// Only call failed when creating the run failed, or its entire job is confirmed
// empty and its exit was collected. Otherwise retrying could launch a duplicate.
func (a *startupAttempt) failed(now time.Time) bool {
	a.active = false
	if a.attempts >= maxStartupAttempts {
		return true
	}
	delay := 2 * time.Second
	if a.attempts == 2 {
		delay = 5 * time.Second
	}
	a.next = now.Add(delay)
	return false
}

func (s *settings) autoStart(k string, enabled bool) {
	if !enabled {
		delete(s.AutoStart, k)
		return
	}
	if s.AutoStart == nil {
		s.AutoStart = make(map[string]bool)
	}
	s.AutoStart[k] = true
}

// Marks survive a rename performed by the manager but never move into sibling
// servers with similar names. Changing the root only changes which marks apply.
func (s *settings) relocateAutoStart(old, dest string) bool {
	old, dest = key(old), key(dest)
	changed := false
	moved := map[string]bool{}
	for k, on := range s.AutoStart {
		if !on || !within(old, k) {
			continue
		}
		if rel, err := filepath.Rel(old, k); err == nil {
			delete(s.AutoStart, k)
			moved[key(filepath.Join(dest, rel))] = true
			changed = true
		}
	}
	for k := range moved {
		s.autoStart(k, true)
	}
	return changed
}

func startupFailureText(serverName string, attempts int, reason string) string {
	return fmt.Sprintf("%s: no arrancó tras %d intentos. Último error: %s.", serverName, attempts, reason)
}

// Report a short useful line instead of discarding the failed job's entire log.
func startupDiagnostic(reason string, raw []byte) string {
	s := strings.ReplaceAll(cleanLog(strings.ToValidUTF8(string(raw), "�")), "\x00", "")
	lines := strings.Split(s, "\n")
	for n := len(lines) - 1; n >= 0; n-- {
		line := strings.TrimSpace(lines[n])
		if line == "" || strings.HasPrefix(line, "exit status ") {
			continue
		}
		lineRunes := []rune(line)
		if len(lineRunes) > 136 {
			line = string(lineRunes[:136]) + "…"
		}
		return reason + " (" + line + ")"
	}
	return reason
}
