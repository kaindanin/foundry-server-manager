package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiscoverNestedOnlyBAT(t *testing.T) {
	r := t.TempDir()
	write := func(dir, name, body string) {
		d := filepath.Join(r, dir)
		if e := os.MkdirAll(d, 0755); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(d, name), []byte(body), 0644); e != nil {
			t.Fatal(e)
		}
	}
	write("Campañas/D&D/Arwulf", "Arwulf.bat", "@echo off\r\nnode resources/app/main.js")
	write("Campañas/D&D/Averno", "Descenso a Averno.BAT", "echo start")
	write("Campañas/Pruebas/Bajo/Proyecto/Último", "Partida 3.bAt", "echo start")
	write("Campañas/Pruebas", "otro.cmd", "echo descartado")
	write("Campañas/D&D/Averno", "readme.txt", "echo descartado")
	write(".", "En la raíz.bat", "echo start")
	_ = os.Symlink(filepath.Dir(r), filepath.Join(r, "externo"))
	got := discover(r)
	if got.err != nil || len(got.rows) != 4 {
		t.Fatalf("%+v", got)
	}
	names := map[string]string{}
	for _, a := range got.rows {
		names[a.chosen] = a.name(r)
	}
	want := map[string]string{"Arwulf.bat": "D&D", "Descenso a Averno.BAT": "D&D", "Partida 3.bAt": "Proyecto", "En la raíz.bat": "En la raíz"}
	for f, n := range want {
		if names[f] != n {
			t.Errorf("%s: got %q want %q", f, names[f], n)
		}
	}
}
func TestServerFolderRename(t *testing.T) {
	r := t.TempDir()
	server := filepath.Join(r, "Alvaro", "D&D5e")
	app := filepath.Join(server, "App")
	if e := os.MkdirAll(app, 0755); e != nil {
		t.Fatal(e)
	}
	bat := filepath.Join(app, "Arranque.bat")
	payload := []byte("@echo off\r\nnode resources/app/main.js")
	if e := os.WriteFile(bat, payload, 0644); e != nil {
		t.Fatal(e)
	}
	a := instance{path: app, chosen: "Arranque.bat"}
	f, ok := a.serverDir(r)
	if !ok || f != server || a.name(r) != "D&D5e" {
		t.Fatalf("got %q %v", f, ok)
	}
	dest := filepath.Join(r, "Alvaro", "Otra campaña")
	changed := relocate(a, server, dest)
	if e := os.Rename(f, dest); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(changed.fullPath())
	if e != nil || string(b) != string(payload) || changed.name(r) != "Otra campaña" {
		t.Fatalf("%v %v", changed, e)
	}
	unsafe := instance{path: filepath.Join(r, "Only"), chosen: "Server.bat"}
	if _, ok := unsafe.serverDir(r); ok {
		t.Fatal("root cannot be renamed")
	}
	unrelated := instance{path: filepath.Join(r, "Alvaro", "D&D5e-2", "App"), chosen: "other.bat"}
	if relocate(unrelated, server, dest) != unrelated {
		t.Fatal("affected an adjacent server")
	}
}

func TestBadRoot(t *testing.T) {
	if d := discover(filepath.Join(t.TempDir(), "missing")); d.err == nil {
		t.Fatal("missing root did not report error")
	}
}
func TestNames(t *testing.T) {
	for _, s := range []string{"", "..", "x.", "LPT1", "lpt²", "con.config", "NUL ", "..\\otro", "a/b", "C:x", `a"b`} {
		if _, e := newFolderName(s); e == nil {
			t.Errorf("%q accepted", s)
		}
	}
	for k, v := range map[string]string{"Arwulf nueva": "Arwulf nueva", "Averno.BAT": "Averno.BAT", "Álvaro v2.4": "Álvaro v2.4"} {
		if n, e := newFolderName(k); e != nil || n != v {
			t.Errorf("%q %v", n, e)
		}
	}
}
func TestLog(t *testing.T) {
	var l logBuffer
	l.Write([]byte(strings.Repeat("x", 70000) + "\nlast"))
	b, v := l.read(0)
	if len(b) > 65536 || !strings.HasSuffix(string(b), "last") {
		t.Fatal("bad log tail")
	}
	if b2, _ := l.read(v); b2 != nil {
		t.Fatal("unchanged log returned")
	}
}

func TestANSILog(t *testing.T) {
	if s := cleanLog("\x1b[32minfo\x1b[0m"); s != "info" {
		t.Fatal(s)
	}
}
