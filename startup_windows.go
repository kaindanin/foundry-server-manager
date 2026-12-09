package main

import (
	"fmt"
	"strings"
	"time"
)

func (m *manager) planStartup(result scan) {
	if m.startupPlanned || m.closing {
		return
	}
	m.startupPlanned = true
	q, missing := planStartup(m.config, result)
	m.startup = q
	m.startupWarnings = append(m.startupWarnings, missing...)
}

func (m *manager) startupFailed(k string, now time.Time, reason string) {
	a := m.startup[k]
	if a == nil {
		return
	}
	if a.failed(now) {
		delete(m.startup, k)
		m.exitNotes[k] = "FALLO DE ARRANQUE AUTOMÁTICO: " + reason
		m.startupWarnings = append(m.startupWarnings, startupFailureText(m.name(&a.server), a.attempts, reason))
		return
	}
	m.exitNotes[k] = fmt.Sprintf("Arranque fallido (%d/%d). Reintentando…", a.attempts, maxStartupAttempts)
}

func (m *manager) launchStartup(now time.Time) (changed bool) {
	if m.closing || m.scanning || len(m.startup) == 0 {
		return false
	}
	// Follow the displayed order and only start entries still found in this scan.
	for _, a := range m.instances {
		k := a.id()
		t := m.startup[k]
		if t == nil || !t.due(now) || m.runs[k] != nil {
			continue
		}
		if !m.config.AutoStart[k] {
			delete(m.startup, k)
			changed = true
			continue
		}
		t.begin(now)
		changed = true
		r, err := launch(a.path, a.chosen)
		if err != nil {
			m.startupFailed(k, now, err.Error())
			continue
		}
		m.runs[k] = r
		delete(m.exitNotes, k)
	}
	return changed
}

func (m *manager) signalStartupWarnings() {
	if !m.closing && len(m.startup) == 0 && len(m.startupWarnings) != 0 && !m.startupWarningPosted {
		m.startupWarningPosted = true
		post(m.hwnd, wmStartupWarning, 0, 0)
	}
}

func (m *manager) showStartupWarnings() {
	m.startupWarningPosted = false
	lines := m.startupWarnings
	m.startupWarnings = nil
	if len(lines) == 0 || m.closing {
		return
	}
	const limit = 8
	extra := ""
	if len(lines) > limit {
		extra = fmt.Sprintf("\nY %d más. Revisa el estado de cada servidor en la lista.", len(lines)-limit)
		lines = lines[:limit]
	}
	message(m.hwnd, "No se pudieron iniciar automáticamente:\n\n"+strings.Join(lines, "\n")+extra+"\n\nComprueba el .bat y que no estén iniciados fuera del gestor.", 0x10030)
}

func (m *manager) collectRuns(now time.Time) bool {
	changed := false
	for k, r := range m.runs {
		n, e := r.active()
		a := m.startup[k]
		if a != nil && a.survived(now) {
			if e != nil {
				// Do not attempt another launch if we cannot establish that this Job is empty.
				delete(m.startup, k)
				m.startupWarnings = append(m.startupWarnings, m.name(&a.server)+": no se pudo comprobar el proceso; no se ha repetido para evitar duplicados")
				changed = true
			} else if n > 0 {
				delete(m.startup, k)
				changed = true
			}
		}
		if e == nil && n == 0 {
			note := "Detenido"
			select {
			case err := <-r.done:
				if err != nil && r.stopping.IsZero() {
					note = "Finalizó con error: " + err.Error()
				}
			default:
				continue // pipes may still drain on the tick after the process ends
			}
			m.exitNotes[k] = note
			closeRun(r)
			delete(m.runs, k)
			if a != nil && a.active && r.stopping.IsZero() {
				reason := note
				if reason == "Detenido" {
					reason = "el .bat terminó antes de completar el arranque"
				}
				log, _ := r.log.read(0)
				m.startupFailed(k, now, startupDiagnostic(reason, log))
			}
			changed = true
		}
	}
	return changed
}
