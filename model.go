package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode/utf16"
)

const defaultRoot = `C:\Foundry\servers`

type settings struct {
	Root      string
	AutoStart map[string]bool `json:"autoStart,omitempty"`
}

func readSettings(path string) (settings, error) {
	s := settings{Root: defaultRoot}
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		return s, nil
	}
	if e != nil {
		return s, e
	}
	e = json.Unmarshal(b, &s)
	if e != nil {
		// A corrupt profile must not start anything, even if part of it parsed.
		s.AutoStart = nil
	} else if s.AutoStart != nil {
		valid := make(map[string]bool)
		for k, enabled := range s.AutoStart {
			if enabled && filepath.IsAbs(k) && strings.EqualFold(filepath.Ext(k), ".bat") {
				valid[key(k)] = true
			}
		}
		s.AutoStart = valid
	}
	if s.Root == "" {
		s.Root = defaultRoot
	}
	return s, e
}
func key(path string) string { return strings.ToLower(filepath.Clean(path)) }

type instance struct{ path, chosen string }

func (a instance) fullPath() string { return filepath.Join(a.path, a.chosen) }
func (a instance) id() string       { return key(a.fullPath()) }

// path is the working directory of the BAT, e.g. .../D&D5e/App.
func (a instance) serverDir(root string) (string, bool) {
	d := filepath.Dir(a.path)
	rel, e := filepath.Rel(root, d)
	if e != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return d, true
}
func (a instance) name(root string) string {
	if folder, ok := a.serverDir(root); ok {
		return filepath.Base(folder)
	}
	return strings.TrimSuffix(a.chosen, filepath.Ext(a.chosen))
}
func within(dir, path string) bool {
	rel, e := filepath.Rel(dir, path)
	return e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
func relocate(a instance, old, new string) instance {
	if within(old, a.path) {
		rel, _ := filepath.Rel(old, a.path)
		a.path = filepath.Join(new, rel)
	}
	return a
}

type scan struct {
	root    string
	rows    []instance
	skipped int
	err     error
}

func discover(root string) (out scan) {
	out.root = root
	i, e := os.Stat(root)
	if e != nil {
		out.err = e
		return
	}
	if !i.IsDir() {
		out.err = errors.New("la ruta no es una carpeta")
		return
	}
	out.err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if filepath.Clean(path) == filepath.Clean(root) {
				return err
			}
			out.skipped++
			return nil
		}
		if path == root {
			return nil
		}
		if d.Type()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() || !strings.EqualFold(filepath.Ext(d.Name()), ".bat") {
			return nil
		}
		out.rows = append(out.rows, instance{path: filepath.Dir(path), chosen: d.Name()})
		return nil
	})
	sort.SliceStable(out.rows, func(i, j int) bool {
		a, b := out.rows[i], out.rows[j]
		x, y := strings.ToLower(a.name(root)), strings.ToLower(b.name(root))
		if x == y {
			return a.id() < b.id()
		}
		return x < y
	})
	return
}
func newFolderName(input string) (string, error) {
	n := strings.TrimSpace(input)
	if n == "" || n == "." || n == ".." || strings.HasSuffix(n, ".") || strings.HasSuffix(n, " ") {
		return "", errors.New("Escribe un nombre válido para la carpeta.")
	}
	if strings.ContainsAny(n, `<>:"/\|?*`) || strings.IndexFunc(n, func(r rune) bool { return r < 32 }) >= 0 {
		return "", errors.New("El nombre no admite barras, comillas ni caracteres reservados de Windows.")
	}
	if len(utf16.Encode([]rune(n))) > 255 {
		return "", errors.New("El nombre es demasiado largo.")
	}
	base := strings.ToUpper(strings.TrimSpace(strings.SplitN(n, ".", 2)[0]))
	switch base {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return "", errors.New("Windows reserva ese nombre.")
	}
	if (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && len([]rune(base)) == 4 {
		if strings.ContainsRune("123456789¹²³", []rune(base)[3]) {
			return "", errors.New("Windows reserva ese nombre.")
		}
	}
	return n, nil
}

var ansiCSI = regexp.MustCompile("\x1b" + "\\[[0-?]*[ -/]*[@-~]")

func cleanLog(s string) string { return ansiCSI.ReplaceAllString(s, "") }

type logBuffer struct {
	mu      sync.Mutex
	b       []byte
	version uint64
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.b = append(l.b, p...)
	const max = 64 * 1024
	if len(l.b) > max {
		cut := len(l.b) - max
		if n := bytes.IndexByte(l.b[cut:], '\n'); n >= 0 && n < 256 {
			cut += n + 1
		}
		l.b = append([]byte(nil), l.b[cut:]...)
	}
	l.version++
	return len(p), nil
}
func (l *logBuffer) read(last uint64) ([]byte, uint64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.version == last {
		return nil, last
	}
	return append([]byte(nil), l.b...), l.version
}
