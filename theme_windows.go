package main

import (
	"path/filepath"
	"syscall"
	"unsafe"
)

type skin struct {
	base, panel, header, console, selected, stripe, rule uintptr
	blue, blueDark, red, redDark, neutral, disabled      uintptr
	hero, label, body, heading, mono                     uintptr
}

var ui skin

func rgb(r, g, b uintptr) uintptr { return r | g<<8 | b<<16 }

var ink = rgb(231, 237, 251)
var muted = rgb(155, 175, 207)
var accent = rgb(106, 200, 255)
var green = rgb(104, 224, 175)
var yellow = rgb(253, 197, 110)
var navy = rgb(14, 24, 44)
var card = rgb(25, 41, 71)
var shellBlue = rgb(18, 33, 61)
var terminalBg = rgb(8, 15, 28)
var border = rgb(47, 68, 101)

func brush(c uintptr) uintptr {
	h, _, _ := gdi.NewProc("CreateSolidBrush").Call(c)
	return h
}
func font(face string, size, weight int) uintptr {
	h, _, _ := gdi.NewProc("CreateFontW").Call(uintptr(-size), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide(face))))
	return h
}
func themeInit() {
	ui = skin{
		base: brush(navy), panel: brush(card), header: brush(shellBlue), console: brush(terminalBg), selected: brush(rgb(35, 59, 101)), stripe: brush(accent), rule: brush(border),
		blue: brush(rgb(98, 195, 255)), blueDark: brush(rgb(65, 153, 220)), red: brush(rgb(105, 47, 63)), redDark: brush(rgb(149, 63, 79)),
		neutral: brush(rgb(42, 65, 101)), disabled: brush(rgb(32, 45, 68)),
		hero: font("Segoe UI", 34, 700), heading: font("Segoe UI", 23, 650), label: font("Segoe UI", 13, 650), body: font("Segoe UI", 15, 400), mono: font("Consolas", 14, 400),
	}
}
func themeDone() {
	for _, h := range []uintptr{ui.base, ui.panel, ui.header, ui.console, ui.selected, ui.stripe, ui.rule, ui.blue, ui.blueDark, ui.red, ui.redDark, ui.neutral, ui.disabled, ui.hero, ui.heading, ui.label, ui.body, ui.mono} {
		if h != 0 {
			gdi.NewProc("DeleteObject").Call(h)
		}
	}
}
func fill(dc, b uintptr, r rect) {
	u("FillRect").Call(dc, uintptr(unsafe.Pointer(&r)), b)
}
func colors(dc, fg, bg uintptr) {
	gdi.NewProc("SetTextColor").Call(dc, fg)
	gdi.NewProc("SetBkColor").Call(dc, bg)
}
func drawLabel(dc, f, fg uintptr, r rect, s string, flags uintptr) {
	old, _, _ := gdi.NewProc("SelectObject").Call(dc, f)
	gdi.NewProc("SetBkMode").Call(dc, 1)
	gdi.NewProc("SetTextColor").Call(dc, fg)
	const safe = 0x800 | 0x8000 // NOPREFIX, END_ELLIPSIS
	t, _ := syscall.UTF16PtrFromString(s)
	u("DrawTextW").Call(dc, uintptr(unsafe.Pointer(t)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags|safe)
	if old != 0 {
		gdi.NewProc("SelectObject").Call(dc, old)
	}
}
func (m *manager) bg(dc uintptr) {
	var r rect
	u("GetClientRect").Call(m.hwnd, uintptr(unsafe.Pointer(&r)))
	fill(dc, ui.base, r)
	if r.R < 640 || r.B < 490 {
		return
	}
	fill(dc, ui.header, rect{0, 0, r.R, 80})
	fill(dc, ui.rule, rect{0, 79, r.R, 80})
	left := (r.R - 66) * 48 / 100
	panel := r.B * 39 / 100
	if panel < 263 {
		panel = 263
	}
	if panel > 320 {
		panel = 320
	}
	fill(dc, ui.panel, rect{44 + left, 141, r.R - 22, 141 + panel})
	fill(dc, ui.rule, rect{22, 136, r.R - 22, 137})
}
func (m *manager) ctlColor(dc, hwnd uintptr) uintptr {
	fg, bg, b := muted, navy, ui.base
	switch hwnd {
	case m.title:
		fg, bg, b = ink, shellBlue, ui.header
	case m.subtitle:
		fg, bg, b = accent, shellBlue, ui.header
	case m.displayName:
		fg, bg, b = ink, card, ui.panel
	case m.infoTitle, m.fileLabel, m.detail:
		fg, bg, b = muted, card, ui.panel
	case m.statusLine:
		fg, bg, b = accent, card, ui.panel
		if r := m.runs[m.selected]; r != nil {
			fg = green
			if !r.stopping.IsZero() {
				fg = yellow
			}
		}
	case m.alias:
		fg, bg, b = ink, terminalBg, ui.console
	case m.terminal:
		fg, bg, b = rgb(179, 231, 211), terminalBg, ui.console
	case m.list:
		fg, bg, b = ink, card, ui.panel
	case m.listTitle, m.termLabel:
		fg = accent
	}
	colors(dc, fg, bg)
	return b
}

type measured struct {
	CtlType, CtlID, ItemID, Width, Height uint32
	ItemData                              uintptr
}
type drawn struct {
	CtlType, CtlID, ItemID, Action, State uint32
	Hwnd, DC                              uintptr
	R                                     rect
	ItemData                              uintptr
}

func (m *manager) draw(d *drawn) bool {
	if d == nil {
		return false
	}
	r := d.R
	if d.CtlID == idList {
		selected := d.State&1 != 0
		b := ui.panel
		if selected {
			b = ui.selected
		}
		fill(d.DC, b, r)
		if d.ItemID >= uint32(len(m.instances)) {
			return true
		}
		a := m.instances[d.ItemID]
		if selected {
			fill(d.DC, ui.stripe, rect{r.L, r.T, r.L + 3, r.B})
		}
		fill(d.DC, ui.rule, rect{r.L + 12, r.B - 1, r.R - 12, r.B})
		drawLabel(d.DC, ui.body, ink, rect{r.L + 14, r.T + 4, r.R - 109, r.T + 26}, m.name(&a), 0x20|4)
		fg := muted
		if x := m.runs[a.id()]; x != nil {
			fg = green
			if !x.stopping.IsZero() {
				fg = yellow
			}
		}
		if m.startup[a.id()] != nil || m.state(&a) == "ERROR" {
			fg = yellow
		}
		drawLabel(d.DC, ui.label, fg, rect{r.R - 100, r.T + 4, r.R - 12, r.T + 26}, m.state(&a), 0x20|4|2)
		p := a.path
		if rel, e := filepath.Rel(m.config.Root, p); e == nil {
			p = rel
			if p == "." {
				p = "Carpeta raíz"
			}
		}
		if m.config.AutoStart[a.id()] {
			p = "AUTO  ·  " + p
		}
		drawLabel(d.DC, ui.label, muted, rect{r.L + 14, r.T + 26, r.R - 12, r.B - 3}, p, 0x20|4)
		if d.State&0x10 != 0 {
			u("DrawFocusRect").Call(d.DC, uintptr(unsafe.Pointer(&r)))
		}
		return true
	}
	if d.CtlType != 4 {
		return false
	}
	if d.CtlID == idAutoStart {
		return m.drawAutoStart(d)
	}
	b, fg := ui.neutral, ink
	if d.CtlID == idStart {
		b, fg = ui.blue, terminalBg
		if d.State&1 != 0 {
			b = ui.blueDark
		}
	}
	if d.CtlID == idStop {
		b, fg = ui.red, ink
		if d.State&1 != 0 {
			b = ui.redDark
		}
	}
	if d.State&4 != 0 {
		b, fg = ui.disabled, muted
	}
	fill(d.DC, b, r)
	drawLabel(d.DC, ui.body, fg, r, get(d.Hwnd), 0x20|4|1)
	if d.State&0x10 != 0 {
		q := rect{r.L + 3, r.T + 3, r.R - 3, r.B - 3}
		u("DrawFocusRect").Call(d.DC, uintptr(unsafe.Pointer(&q)))
	}
	return true
}

func rounded(dc, b uintptr, r rect, diameter int32) {
	selectObject := gdi.NewProc("SelectObject")
	oldBrush, _, _ := selectObject.Call(dc, b)
	nullPen, _, _ := gdi.NewProc("GetStockObject").Call(8)
	oldPen, _, _ := selectObject.Call(dc, nullPen)
	gdi.NewProc("RoundRect").Call(dc, uintptr(r.L), uintptr(r.T), uintptr(r.R), uintptr(r.B), uintptr(diameter), uintptr(diameter))
	selectObject.Call(dc, oldPen)
	selectObject.Call(dc, oldBrush)
}

func (m *manager) drawAutoStart(d *drawn) bool {
	r := d.R
	fill(d.DC, ui.panel, r)
	on := m.config.AutoStart[m.selected]
	track, thumb, fg := ui.neutral, ui.stripe, ink
	if on {
		track, thumb = ui.blue, ui.header
	}
	if d.State&4 != 0 {
		track, fg = ui.disabled, muted
	}
	center := (r.T + r.B) / 2
	x := r.L + 5
	rounded(d.DC, track, rect{x, center - 9, x + 36, center + 9}, 18)
	if on {
		x += 18
	}
	rounded(d.DC, thumb, rect{x + 3, center - 6, x + 15, center + 6}, 12)
	drawLabel(d.DC, ui.body, fg, rect{r.L + 51, r.T, r.R - 3, r.B}, get(d.Hwnd), 0x20|4)
	if d.State&0x10 != 0 {
		u("DrawFocusRect").Call(d.DC, uintptr(unsafe.Pointer(&r)))
	}
	return true
}
