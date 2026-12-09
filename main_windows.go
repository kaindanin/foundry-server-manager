package main

import (
	_ "embed"
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

var user = syscall.NewLazyDLL("user32.dll")
var shell = syscall.NewLazyDLL("shell32.dll")
var gdi = syscall.NewLazyDLL("gdi32.dll")

func u(name string) *syscall.LazyProc { return user.NewProc(name) }

var def = u("DefWindowProcW")
var send = u("SendMessageW")
var msgBox = u("MessageBoxW")
var move = u("MoveWindow")
var enable = u("EnableWindow")
var show = u("ShowWindow")
var getText = u("GetWindowTextW")
var setText = u("SetWindowTextW")
var createWindow = u("CreateWindowExW")
var trayNotify = shell.NewProc("Shell_NotifyIconW")

func wide(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func callText(h uintptr, s string) {
	p, _ := syscall.UTF16PtrFromString(s)
	setText.Call(h, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
}
func get(h uintptr) string {
	b := make([]uint16, 4096)
	getText.Call(h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b)
}
func message(h uintptr, s string, style uintptr) uintptr {
	a, _ := syscall.UTF16PtrFromString(s)
	b, _ := syscall.UTF16PtrFromString("Gestor de Foundry")
	v, _, _ := msgBox.Call(h, uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(b)), style)
	runtime.KeepAlive(a)
	runtime.KeepAlive(b)
	return v
}
func flag(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}
func post(h, m, a, b uintptr) { u("PostMessageW").Call(h, m, a, b) }

type point struct{ X, Y int32 }
type rect struct{ L, T, R, B int32 }
type winmsg struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pt             point
	Private        uint32
}
type wndClass struct {
	Size, Style                                               uint32
	Proc                                                      uintptr
	ClassExtra, WindowExtra                                   int32
	Instance, Icon, Cursor, Background, Menu, Name, SmallIcon uintptr
}
type notification struct {
	Size                uint32
	Hwnd                uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Version             uint32
	Title               [64]uint16
	InfoFlags           uint32
	Guid                [16]byte
	BalloonIcon         uintptr
}

const className = "FoundryManager.Alvaro.1"
const wmTray = 0x8001
const wmShow = 0x8002
const wmExit = 0x8003
const wmStartupWarning = 0x8004

var inst, icon, taskbarCreated uintptr
var app *manager

//go:embed icono.ico
var bundledIcon []byte

func wndProc(h, m, a, b uintptr) uintptr {
	if app != nil {
		if m == taskbarCreated && m != 0 {
			if !app.addTray() {
				app.restore()
			}
			return 0
		}
		switch m {
		case 0x14:
			if app.hwnd != 0 {
				app.bg(a)
				return 1
			}
		case 0x2b:
			if b != 0 && app.draw((*drawn)(unsafe.Pointer(b))) {
				return 1
			}
		case 0x2c:
			if b != 0 && a == idList {
				(*measured)(unsafe.Pointer(b)).Height = 48
				return 1
			}
		case 0x133, 0x134, 0x138:
			return app.ctlColor(a, b)
		case 5:
			if app.hwnd != 0 {
				app.layout()
			}
			return 0
		case 0x0111:
			if app.hwnd != 0 {
				app.command(int(a&0xffff), int(a>>16)&0xffff)
			}
			return 0
		case 0x0113:
			app.tick()
			return 0
		case 0x0010:
			if app.added {
				show.Call(h, 0)
			} else {
				app.exit()
			}
			return 0
		case 0x0002:
			if app.added {
				app.tray(2)
			}
			u("PostQuitMessage").Call(0)
			return 0
		case wmShow:
			app.restore()
			return 0
		case wmExit:
			app.exit()
			return 0
		case wmStartupWarning:
			app.showStartupWarnings()
			return 0
		case wmTray:
			switch b {
			case 0x0202, 0x0203:
				app.restore()
			case 0x0205, 0x007b:
				app.trayMenu()
			}
			return 0
		case 0x0024:
			// Set a minimum usable window size.
			p := (*[5]point)(unsafe.Pointer(b))
			p[3] = point{738, 580}
			return 0
		}
	}
	v, _, _ := def.Call(h, m, a, b)
	return v
}

func main() {
	if len(os.Args) >= 2 {
		switch os.Args[1] {
		case "--serve":
			if len(os.Args) == 4 {
				os.Exit(serve(os.Args[2], os.Args[3]))
			}
			os.Exit(2)
		}
	}
	runtime.LockOSThread()
	mutex, _, err := kernel.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(wide(`Local\FoundryManager.Alvaro.1`))))
	if mutex == 0 {
		message(0, fmt.Sprintf("No se pudo abrir el gestor: %v", err), 0x10)
		return
	}
	defer syscall.CloseHandle(syscall.Handle(mutex))
	if err == syscall.Errno(183) {
		h, _, _ := u("FindWindowW").Call(uintptr(unsafe.Pointer(wide(className))), 0)
		if h != 0 {
			post(h, wmShow, 0, 0)
		} else {
			message(0, "El gestor ya se está abriendo.", 0x40)
		}
		return
	}
	u("SetProcessDPIAware").Call()
	inst, _, _ = kernel.NewProc("GetModuleHandleW").Call(0)
	if len(bundledIcon) > 22 {
		icon, _, _ = u("CreateIconFromResourceEx").Call(uintptr(unsafe.Pointer(&bundledIcon[22])), uintptr(len(bundledIcon)-22), 1, 0x30000, 32, 32, 0)
	}
	if icon == 0 {
		icon, _, _ = u("LoadIconW").Call(0, 32512)
	}
	cursor, _, _ := u("LoadCursorW").Call(0, 32512)
	p, _ := syscall.UTF16PtrFromString(className)
	wc := wndClass{Size: uint32(unsafe.Sizeof(wndClass{})), Style: 3, Proc: syscall.NewCallback(wndProc), Instance: inst, Icon: icon, SmallIcon: icon, Cursor: cursor, Background: 16, Name: uintptr(unsafe.Pointer(p))}
	if n, _, e := u("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc))); n == 0 {
		message(0, e.Error(), 0x10)
		return
	}
	runtime.KeepAlive(p)
	taskbarCreated, _, _ = u("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	themeInit()
	defer themeDone()
	app = newManager()
	h, _, e := createWindow.Call(0, uintptr(unsafe.Pointer(wide(className))), uintptr(unsafe.Pointer(wide("Gestor de servidores Foundry"))), 0x00cf0000, 0x80000000, 0x80000000, 990, 740, 0, 0, inst, 0)
	if h == 0 {
		message(0, e.Error(), 0x10)
		return
	}
	app.hwnd = h
	app.init()
	app.refresh()
	app.addTray()
	u("SetTimer").Call(h, 1, 400, 0)
	show.Call(h, 5)
	u("UpdateWindow").Call(h)
	var m winmsg
	for {
		r, _, _ := u("GetMessageW").Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		// Standard tab navigation in this modeless window.
		handled, _, _ := u("IsDialogMessageW").Call(h, uintptr(unsafe.Pointer(&m)))
		if handled == 0 {
			u("TranslateMessage").Call(uintptr(unsafe.Pointer(&m)))
			u("DispatchMessageW").Call(uintptr(unsafe.Pointer(&m)))
		}
	}
}
