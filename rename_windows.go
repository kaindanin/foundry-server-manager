package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

func nativePath(p string) string {
	if strings.HasPrefix(p, `\\?\`) {
		return p
	}
	if strings.HasPrefix(p, `\\`) {
		return `\\?\UNC\` + p[2:]
	}
	return `\\?\` + p
}
func renameFolder(source, dest string) error {
	source = filepath.Clean(source)
	dest = filepath.Clean(dest)
	if !filepath.IsAbs(source) || filepath.Dir(source) != filepath.Dir(dest) {
		return fmt.Errorf("solo se puede renombrar la carpeta dentro de su ubicación actual")
	}
	f, e := os.Lstat(source)
	if e != nil {
		return e
	}
	if !f.IsDir() || f.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return fmt.Errorf("la ruta original no es una carpeta normal")
	}
	if d, e := os.Lstat(dest); e == nil {
		if !strings.EqualFold(source, dest) || !os.SameFile(d, f) {
			return fmt.Errorf("ya existe ese nombre en la misma ubicación")
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	// Unlike os.Rename on Windows, MoveFileW never replaces another file.
	ok, _, e := kernel.NewProc("MoveFileW").Call(uintptr(unsafe.Pointer(wide(nativePath(source)))), uintptr(unsafe.Pointer(wide(nativePath(dest)))))
	if ok == 0 {
		if e == syscall.Errno(183) || e == syscall.Errno(80) {
			return fmt.Errorf("ya existe ese nombre; no se ha sobrescrito nada")
		}
		return e
	}
	return nil
}
