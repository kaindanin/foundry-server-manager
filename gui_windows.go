package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	idList = 101 + iota
	idRefresh
	idRoot
	idStart
	idStop
	idRename
	idAlias
	idUpdate
	idAutoStart
)

type manager struct {
	updateAuth                                                                                                       chan error
	updateBtn                                                                                                        uintptr
	hwnd, where, global, list, refreshBtn, rootBtn, detail, startBtn, stopBtn, renameBtn, alias, terminal, termLabel uintptr
	title, subtitle, listTitle, infoTitle, fileLabel, displayName, statusLine, footer                                uintptr
	scans                                                                                                            chan scan
	scanning                                                                                                         bool
	instances                                                                                                        []instance
	config                                                                                                           settings
	configPath, settingsError                                                                                        string
	selected                                                                                                         string
	logVersion                                                                                                       uint64
	added                                                                                                            bool
	runs                                                                                                             map[string]*run
	exitNotes                                                                                                        map[string]string
	autoBtn                                                                                                          uintptr
	startup                                                                                                          startupQueue
	startupPlanned, startupWarningPosted, closing                                                                    bool
	startupWarnings                                                                                                  []string
	refreshing                                                                                                       bool
}

// The default is unchanged. An isolated preview can choose a separate profile at build time.
var profileDirectory = "FoundryManager"

func newManager() *manager {
	dir, _ := os.UserConfigDir()
	path := filepath.Join(dir, profileDirectory, "perfil.json")
	c, e := readSettings(path)
	m := &manager{config: c, configPath: path, runs: map[string]*run{}, exitNotes: map[string]string{}, scans: make(chan scan, 1)}
	if e != nil {
		m.settingsError = "No se pudo leer el perfil: " + e.Error()
	}
	return m
}
func (m *manager) save() error {
	path := m.configPath
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	b, e := json.MarshalIndent(m.config, "", "  ")
	if e != nil {
		return e
	}
	tmp, e := os.CreateTemp(filepath.Dir(path), "perfil-*.tmp")
	if e != nil {
		return e
	}
	name := tmp.Name()
	defer os.Remove(name)
	_, e = tmp.Write(b)
	ec := tmp.Close()
	if e != nil {
		return e
	}
	if ec != nil {
		return ec
	}
	if e = os.Rename(name, path); e == nil {
		m.settingsError = ""
	}
	return e
}
func (m *manager) control(cls, caption string, id int, style, ex uintptr) uintptr {
	h, _, _ := createWindow.Call(ex, uintptr(unsafe.Pointer(wide(cls))), uintptr(unsafe.Pointer(wide(caption))), 0x50000000|style, 0, 0, 1, 1, m.hwnd, uintptr(id), inst, 0)
	font, _, _ := gdi.NewProc("GetStockObject").Call(17)
	send.Call(h, 0x30, font, 1)
	return h
}
func (m *manager) init() {
	m.title = m.control("STATIC", "Foundry", 0, 0x80, 0)
	m.subtitle = m.control("STATIC", "GESTOR DE SERVIDORES  /  "+buildVersion, 0, 0x80, 0)
	m.where = m.control("STATIC", "", 0, 0x4080, 0)
	m.global = m.control("STATIC", "", 0, 0x4080, 0)
	m.listTitle = m.control("STATIC", "INSTANCIAS", 0, 0, 0)
	m.infoTitle = m.control("STATIC", "SERVIDOR SELECCIONADO", 0, 0, 0)
	m.displayName = m.control("STATIC", "", 0, 0x4080, 0)
	m.statusLine = m.control("STATIC", "", 0, 0x4080, 0)
	m.list = m.control("LISTBOX", "", idList, 0x200000|0x10000|0x100|0x40|0x10|1, 0)
	send.Call(m.list, 0x1a0, 0, 48)
	m.updateBtn = m.control("BUTTON", "Buscar actualización", idUpdate, 0x10000|0xb, 0)
	m.refreshBtn = m.control("BUTTON", "Reescanear", idRefresh, 0x10000|0xb, 0)
	m.rootBtn = m.control("BUTTON", "Cambiar carpeta…", idRoot, 0x10000|0xb, 0)
	m.detail = m.control("STATIC", "", 0, 0x8080, 0)
	m.startBtn = m.control("BUTTON", "Iniciar", idStart, 0x10000|0xb, 0)
	m.stopBtn = m.control("BUTTON", "Detener", idStop, 0x10000|0xb, 0)
	m.autoBtn = m.control("BUTTON", "Arranque automático: no", idAutoStart, 0x10000|0xb, 0)
	m.fileLabel = m.control("STATIC", "NOMBRE DE LA CARPETA", 0, 0, 0)
	m.alias = m.control("EDIT", "", idAlias, 0x10000|0x80, 0x200)
	send.Call(m.alias, 0xc5, 255, 0)
	m.renameBtn = m.control("BUTTON", "Renombrar", idRename, 0x10000|0xb, 0)
	m.termLabel = m.control("STATIC", "CONSOLA  /  SALIDA DEL SERVIDOR", 0, 0, 0)
	m.footer = m.control("STATIC", "Solo se gestionan los servidores iniciados aquí. La X oculta la ventana.", 0, 0x4080, 0)
	m.terminal = m.control("EDIT", "", 0, 0x200000|0x100000|0x800|0x80|0x40|4|0x10000, 0)
	send.Call(m.terminal, 0xd3, 3, 7|(7<<16))
	send.Call(m.terminal, 0xc5, 262144, 0)
	for h, f := range map[uintptr]uintptr{m.title: ui.hero, m.subtitle: ui.label, m.where: ui.body, m.global: ui.body, m.listTitle: ui.label, m.infoTitle: ui.label, m.displayName: ui.heading, m.statusLine: ui.label, m.fileLabel: ui.label, m.detail: ui.body, m.termLabel: ui.label, m.footer: ui.body, m.terminal: ui.mono, m.alias: ui.body} {
		send.Call(h, 0x30, f, 1)
	}
	m.layout()
}
func (m *manager) layout() {
	var r rect
	u("GetClientRect").Call(m.hwnd, uintptr(unsafe.Pointer(&r)))
	ww, hh := int(r.R), int(r.B)
	if ww < 640 || hh < 490 {
		return
	}
	place := func(h uintptr, x, y, wid, hei int) {
		move.Call(h, uintptr(x), uintptr(y), uintptr(wid), uintptr(hei), 1)
	}
	const pad = 22
	left := (ww - 3*pad) * 48 / 100
	right := ww - 3*pad - left
	x := 2*pad + left
	panel := hh * 39 / 100
	if panel < 263 {
		panel = 263
	}
	if panel > 320 {
		panel = 320
	}
	const y = 141
	termY := y + panel + 38
	place(m.title, pad, 12, 270, 43)
	place(m.subtitle, pad, 59, ww-290, 18)
	place(m.refreshBtn, ww-264, 25, 100, 34)
	place(m.rootBtn, ww-152, 25, 130, 34)
	place(m.where, pad, 87, ww-2*pad, 20)
	place(m.global, pad, 110, ww-2*pad, 18)
	place(m.listTitle, pad, y, left, 20)
	place(m.list, pad, y+23, left, panel-23)
	place(m.infoTitle, x+16, y+12, right-32, 19)
	place(m.displayName, x+16, y+36, right-32, 31)
	place(m.statusLine, x+16, y+72, right-32, 20)
	place(m.detail, x+16, y+96, right-32, 20)
	place(m.startBtn, x+16, y+124, 104, 34)
	place(m.stopBtn, x+130, y+124, 104, 34)
	place(m.autoBtn, x+16, y+165, right-32, 32)
	place(m.fileLabel, x+16, y+207, right-32, 18)
	place(m.alias, x+16, y+228, right-133, 27)
	place(m.renameBtn, x+right-108, y+225, 92, 32)
	place(m.termLabel, pad, termY-25, ww-44, 20)
	place(m.terminal, pad, termY, ww-44, hh-termY-36)
	place(m.footer, pad, hh-26, ww-208, 18)
	place(m.updateBtn, ww-174, hh-32, 152, 28)
	u("InvalidateRect").Call(m.hwnd, 0, 1)
}
func (m *manager) current() *instance {
	for i := range m.instances {
		if m.instances[i].id() == m.selected {
			return &m.instances[i]
		}
	}
	return nil
}
func (m *manager) name(a *instance) string { return a.name(m.config.Root) }
func (m *manager) state(a *instance) string {
	if r := m.runs[a.id()]; r != nil {
		if !r.stopping.IsZero() {
			return "DETENIENDO"
		}
		if m.startup[a.id()] != nil {
			return "ARRANCANDO"
		}
		return "EN MARCHA"
	}
	if m.startup[a.id()] != nil {
		return "PENDIENTE"
	}
	if strings.HasPrefix(m.exitNotes[a.id()], "FALLO DE ARRANQUE AUTOMÁTICO:") {
		return "ERROR"
	}
	return "NO INICIADO"
}
func (m *manager) redrawList() {
	m.refreshing = true
	send.Call(m.list, 0xb, 0, 0)
	top, _, _ := send.Call(m.list, 0x18e, 0, 0)
	send.Call(m.list, 0x184, 0, 0)
	selected := -1
	for i := range m.instances {
		a := &m.instances[i]
		line := m.name(a) + "  |  " + m.state(a)
		send.Call(m.list, 0x180, 0, uintptr(unsafe.Pointer(wide(line))))
		if a.id() == m.selected {
			selected = i
		}
	}
	if selected >= 0 {
		send.Call(m.list, 0x186, uintptr(selected), 0)
	}
	if int32(top) > 0 && int(top) < len(m.instances) {
		send.Call(m.list, 0x197, top, 0)
	}
	send.Call(m.list, 0xb, 1, 0)
	u("InvalidateRect").Call(m.list, 0, 1)
	m.refreshing = false
}
func (m *manager) refresh() {
	if m.scanning {
		return
	}
	m.scanning = true
	root := m.config.Root
	callText(m.where, "Carpeta: "+root)
	callText(m.global, "Buscando archivos .bat en todas las subcarpetas…")
	enable.Call(m.refreshBtn, 0)
	enable.Call(m.rootBtn, 0)
	m.details(false)
	go func() { m.scans <- discover(root) }()
}
func (m *manager) applyScan(result scan) {
	m.scanning = false
	enable.Call(m.refreshBtn, 1)
	enable.Call(m.rootBtn, 1)
	rows := result.rows
	if result.err != nil {
		callText(m.global, "No se pudo leer la carpeta. Comprueba la ruta con Cambiar carpeta.")
	} else {
		n := len(rows)
		msg := fmt.Sprintf("%d archivos .bat encontrados en todos los niveles", n)
		if n == 1 {
			msg = "1 archivo .bat encontrado"
		}
		if n == 0 {
			msg = "No se encontró ningún .bat. Revisa la carpeta de arriba."
		}
		if result.skipped > 0 {
			msg += fmt.Sprintf("  •  %d rutas sin acceso", result.skipped)
		}
		if m.settingsError != "" {
			msg += "  •  " + m.settingsError
		}
		callText(m.global, msg)
	}
	seen := map[string]bool{}
	for _, a := range rows {
		seen[a.id()] = true
	}
	for _, a := range m.instances {
		if k := a.id(); m.runs[k] != nil && !seen[k] {
			rows = append(rows, a)
		}
	}
	m.instances = rows
	m.planStartup(result)
	for k, a := range m.startup {
		if !seen[k] && m.runs[k] == nil {
			delete(m.startup, k)
			m.startupWarnings = append(m.startupWarnings, m.name(&a.server)+": el .bat dejó de aparecer en el escaneo")
		}
	}
	if m.current() == nil {
		m.selected = ""
		if len(rows) > 0 {
			m.selected = rows[0].id()
		}
	}
	m.redrawList()
	m.details(true)
}
func (m *manager) details(reset bool) {
	a := m.current()
	if reset {
		m.logVersion = 0
		callText(m.terminal, "")
	}
	if a == nil {
		callText(m.displayName, "Ninguna instancia seleccionada")
		callText(m.statusLine, "")
		callText(m.detail, "")
		callText(m.alias, "")
		callText(m.autoBtn, "Arranque automático: no")
		for _, h := range []uintptr{m.startBtn, m.stopBtn, m.alias, m.renameBtn, m.autoBtn} {
			enable.Call(h, 0)
		}
		return
	}
	k := a.id()
	r := m.runs[k]
	rel, e := filepath.Rel(m.config.Root, a.fullPath())
	if e != nil {
		rel = a.fullPath()
	}
	callText(m.displayName, m.name(a))
	callText(m.detail, rel)
	status := m.state(a)
	if note := m.exitNotes[k]; note != "" && r == nil {
		status = note
	}
	if t := m.startup[k]; t != nil && t.active {
		status = fmt.Sprintf("Arrancando automáticamente (%d/%d)…", t.attempts, maxStartupAttempts)
	}
	callText(m.statusLine, status)
	auto := "No"
	if m.config.AutoStart[k] {
		auto = "Sí"
	}
	callText(m.autoBtn, "Arranque automático: "+auto)
	u("InvalidateRect").Call(m.autoBtn, 0, 1)
	enable.Call(m.autoBtn, flag(!m.scanning))
	if reset {
		callText(m.alias, m.name(a))
	}
	enable.Call(m.startBtn, flag(r == nil && m.startup[k] == nil && !m.scanning))
	enable.Call(m.stopBtn, flag(r != nil && r.stopping.IsZero()))
	folder, canRename := a.serverDir(m.config.Root)
	canRename = canRename && r == nil && !m.scanning && !m.busyBelow(folder)
	enable.Call(m.alias, flag(canRename))
	enable.Call(m.renameBtn, flag(canRename))
	if r == nil {
		callText(m.terminal, "")
	} else {
		m.displayLog(r)
	}
}
func (m *manager) displayLog(r *run) {
	if b, v := r.log.read(m.logVersion); b != nil {
		// Preserve readable UTF-8 output; remove NULs and convert LF for Win32 EDIT.
		s := cleanLog(strings.ToValidUTF8(string(b), "�"))
		s = strings.ReplaceAll(s, "\x00", "")
		s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
		previous, _, _ := send.Call(m.terminal, 0xce, 0, 0)
		callText(m.terminal, s)
		if previous > 0 {
			send.Call(m.terminal, 0xb6, 0, previous)
		}
		clientLines := uintptr(8)
		var rect rect
		u("GetClientRect").Call(m.terminal, uintptr(unsafe.Pointer(&rect)))
		if rect.B >= 24 {
			clientLines = uintptr(rect.B / 18)
		}
		total, _, _ := send.Call(m.terminal, 0xba, 0, 0)
		if total < previous+clientLines+8 || previous == 0 {
			send.Call(m.terminal, 0xb1, uintptr(len(syscall.StringToUTF16(s))-1), uintptr(len(syscall.StringToUTF16(s))-1))
			send.Call(m.terminal, 0xb7, 0, 0)
		}
		m.logVersion = v
	}
}
func (m *manager) tick() {
	select {
	case err := <-m.updateAuth:
		m.updateAuth = nil
		if err != nil {
			message(m.hwnd, err.Error(), 0x10)
		} else {
			message(m.hwnd, "GitHub autorizado. Pulsa Buscar actualización para continuar.", 0x40)
		}
	default:
	}
	select {
	case result := <-m.scans:
		m.applyScan(result)
	default:
	}
	now := time.Now()
	changed := m.collectRuns(now)
	changed = m.launchStartup(now) || changed
	m.signalStartupWarnings()
	if changed {
		m.redrawList()
		m.details(false)
	}
	if r := m.runs[m.selected]; r != nil {
		m.displayLog(r)
	}
}
func (m *manager) command(id, notification int) {
	if id == idList && notification == 1 && !m.refreshing {
		i, _, _ := send.Call(m.list, 0x188, 0, 0)
		if i < uintptr(len(m.instances)) {
			m.selected = m.instances[i].id()
			m.details(true)
		}
		return
	}
	if notification != 0 && id != idList {
		return
	}
	switch id {
	case idUpdate:
		m.openUpdates()
		return
	case idRefresh:
		m.refresh()
		return
	case idRoot:
		m.changeFolder()
		return
	}
	a := m.current()
	if a == nil {
		return
	}
	k := a.id()
	switch id {
	case idAutoStart:
		if m.scanning {
			return
		}
		old := m.config.AutoStart[k]
		if !old && message(m.hwnd, "¿Arrancar automáticamente "+m.name(a)+" al abrir el gestor?\n\nActívalo solo si otra tarea o programa no arranca esta instancia por separado.", 0x24|0x100) != 6 {
			return
		}
		m.config.autoStart(k, !old)
		if e := m.save(); e != nil {
			m.config.autoStart(k, old)
			message(m.hwnd, "No se pudo guardar el arranque automático: "+e.Error(), 0x30)
			return
		}
		if old {
			delete(m.startup, k)
			if m.runs[k] == nil {
				delete(m.exitNotes, k)
			}
		}
		m.redrawList()
		m.details(false)
	case idStart:
		if m.runs[k] != nil || m.startup[k] != nil || m.scanning {
			return
		}
		if message(m.hwnd, "Iniciar "+m.name(a)+" con "+a.chosen+"?\n\nSi ya está en marcha fuera del gestor, cancela para no duplicarlo.", 0x24|0x100) != 6 {
			return
		}
		r, e := launch(a.path, a.chosen)
		if e != nil {
			message(m.hwnd, e.Error(), 0x10)
			return
		}
		m.runs[k] = r
		delete(m.exitNotes, k)
		m.redrawList()
		m.details(true)
	case idStop:
		if r := m.runs[k]; r != nil && r.stopping.IsZero() {
			if message(m.hwnd, "¿Forzar el cierre de "+m.name(a)+"?\n\nSolo se cerrarán los procesos de esta instancia. Los jugadores se desconectarán y se pueden perder cambios sin guardar.", 0x34|0x100) != 6 {
				return
			}
			if m.runs[k] != r {
				return
			}
			if e := r.force(); e != nil {
				message(m.hwnd, "No se pudo detener: "+e.Error(), 0x10)
				return
			}
			delete(m.startup, k) // An explicit stop cancels pending automatic retries.
			r.stopping = time.Now()
			m.redrawList()
			m.details(false)
			m.tick()
		}
	case idRename:
		folder, ok := a.serverDir(m.config.Root)
		if !ok || m.runs[k] != nil || m.scanning || m.busyBelow(folder) {
			return
		}
		n, e := newFolderName(get(m.alias))
		if e != nil {
			message(m.hwnd, e.Error(), 0x30)
			return
		}
		if filepath.Base(folder) == n {
			return
		}
		dest := filepath.Join(filepath.Dir(folder), n)
		folderRel, _ := filepath.Rel(m.config.Root, folder)
		destRel, _ := filepath.Rel(m.config.Root, dest)
		if message(m.hwnd, "¿Renombrar la carpeta?\n"+folderRel+"  →  "+destRel+"\n\nComprueba que no esté en marcha fuera del gestor. Cambiarán las rutas de sus archivos; los accesos directos y rutas absolutas anteriores pueden dejar de funcionar.", 0x24|0x100) != 6 {
			return
		}
		if m.busyBelow(folder) {
			return
		}
		updated := relocate(*a, folder, dest)
		if e = renameFolder(folder, dest); e != nil {
			message(m.hwnd, "No se pudo renombrar: "+e.Error(), 0x30)
			return
		}
		for i, t := range m.instances {
			if within(folder, t.path) {
				delete(m.exitNotes, t.id())
				m.instances[i] = relocate(t, folder, dest)
			}
		}
		if m.config.relocateAutoStart(folder, dest) {
			if e = m.save(); e != nil {
				message(m.hwnd, "Se renombró la carpeta, pero no se pudo guardar la nueva ruta del arranque automático: "+e.Error(), 0x30)
			}
		}
		m.selected = updated.id()
		m.refresh()
	}
}
func (m *manager) busyBelow(folder string) bool {
	if folder == "" {
		return false
	}
	for _, a := range m.instances {
		if (m.runs[a.id()] != nil || m.startup[a.id()] != nil) && within(folder, a.path) {
			return true
		}
	}
	return false
}
func (m *manager) changeFolder() {
	if m.scanning {
		return
	}
	if len(m.runs) > 0 || len(m.startup) > 0 {
		message(m.hwnd, "Detén los servidores gestionados y espera a que termine el arranque automático antes de cambiar de carpeta.", 0x30)
		return
	}
	// SHBrowseForFolder is present on supported Windows; no registry changes.
	type browseInfo struct {
		hwnd, root, display, title uintptr
		flags                      uint32
		callback, param            uintptr
		image                      int32
	}
	ole := syscall.NewLazyDLL("ole32.dll")
	hr, _, _ := ole.NewProc("CoInitializeEx").Call(0, 2)
	if int32(hr) < 0 {
		message(m.hwnd, "No se pudo abrir el selector de carpetas.", 0x10)
		return
	}
	defer ole.NewProc("CoUninitialize").Call()
	var display, path [260]uint16
	title, _ := syscall.UTF16PtrFromString("Selecciona la carpeta que contiene los servidores")
	info := browseInfo{hwnd: m.hwnd, display: uintptr(unsafe.Pointer(&display[0])), title: uintptr(unsafe.Pointer(title)), flags: 0x41}
	p, _, _ := shell.NewProc("SHBrowseForFolderW").Call(uintptr(unsafe.Pointer(&info)))
	if p == 0 {
		return
	}
	defer ole.NewProc("CoTaskMemFree").Call(p)
	if v, _, _ := shell.NewProc("SHGetPathFromIDListW").Call(p, uintptr(unsafe.Pointer(&path[0]))); v == 0 {
		return
	}
	target := syscall.UTF16ToString(path[:])
	old := m.config.Root
	m.config.Root = target
	if e := m.save(); e != nil {
		m.config.Root = old
		message(m.hwnd, "No se pudo guardar: "+e.Error(), 0x10)
		return
	}
	m.refresh()
}
func (m *manager) tray(op uintptr) bool {
	d := notification{Hwnd: m.hwnd, ID: 1, Flags: 7, Callback: wmTray, Icon: icon}
	d.Size = uint32(unsafe.Sizeof(d))
	copy(d.Tip[:], syscall.StringToUTF16("Gestor de servidores Foundry"))
	v, _, _ := trayNotify.Call(op, uintptr(unsafe.Pointer(&d)))
	return v != 0
}
func (m *manager) addTray() bool { m.added = m.tray(0) || m.tray(1); return m.added }
func (m *manager) restore() {
	show.Call(m.hwnd, 9)
	u("SetForegroundWindow").Call(m.hwnd)
}
func (m *manager) popup(labels []string) int {
	h, _, _ := u("CreatePopupMenu").Call()
	if h == 0 {
		return 0
	}
	defer u("DestroyMenu").Call(h)
	for i, label := range labels {
		u("AppendMenuW").Call(h, 0, uintptr(i+1), uintptr(unsafe.Pointer(wide(label))))
	}
	var p point
	u("GetCursorPos").Call(uintptr(unsafe.Pointer(&p)))
	u("SetForegroundWindow").Call(m.hwnd)
	n, _, _ := u("TrackPopupMenu").Call(h, 0x102, uintptr(p.X), uintptr(p.Y), 0, m.hwnd, 0)
	post(m.hwnd, 0, 0, 0)
	return int(n)
}
func (m *manager) trayMenu() {
	switch m.popup([]string{"Abrir gestor", "Salir del gestor"}) {
	case 1:
		m.restore()
	case 2:
		post(m.hwnd, wmExit, 0, 0)
	}
}
func (m *manager) exit() {
	m.closing = true
	m.tick()
	if len(m.runs) > 0 {
		m.closing = false
		m.restore()
		message(m.hwnd, "Detén primero los servidores desde el gestor. Si solo quieres ocultar la ventana, usa la X.", 0x40)
		return
	}
	u("KillTimer").Call(m.hwnd, 1)
	u("DestroyWindow").Call(m.hwnd)
}
