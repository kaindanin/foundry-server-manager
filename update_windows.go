package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// Run in the staged executable so the original can exit and release its image.
func finishUpdate(destination string, parent string) error {
	id, err := strconv.ParseUint(parent, 10, 32)
	if err != nil {
		return err
	}
	handle, err := syscall.OpenProcess(0x00100000, false, uint32(id))
	if err == nil {
		result, waitErr := syscall.WaitForSingleObject(handle, 30000)
		syscall.CloseHandle(handle)
		if waitErr != nil || result != 0 {
			return fmt.Errorf("El gestor anterior sigue abierto")
		}
	} else if err != syscall.Errno(87) {
		return err
	}
	source, err := os.Executable()
	if err != nil {
		return err
	}
	if err := replaceExecutable(source, destination); err != nil {
		return err
	}
	return exec.Command(destination).Start()
}

func replaceExecutable(source, destination string) error {
	f, err := os.Open(source)
	if err != nil {
		return err
	}
	defer f.Close()
	tmp, err := os.CreateTemp(filepath.Dir(destination), ".foundry-swap-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, f)
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(tmp.Name(), destination); err != nil {
		return err
	}
	return nil
}

func init() {
	if len(os.Args) == 4 && os.Args[1] == "--finish-update" {
		if err := finishUpdate(os.Args[2], os.Args[3]); err != nil {
			message(0, err.Error(), 0x10)
			os.Exit(1)
		}
		os.Exit(0)
	}
}

func (m *manager) openUpdates() {
	if len(m.runs) != 0 || len(m.startup) != 0 || !m.startupPlanned {
		message(m.hwnd, "Detén los servidores y espera a que termine el escaneo o el arranque automático.", 0x40)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	r, err := lookupRelease(ctx)
	cancel()
	if err != nil {
		message(m.hwnd, err.Error(), 0x10)
		return
	}
	available, err := newer(r.Tag)
	if err != nil {
		message(m.hwnd, err.Error(), 0x10)
		return
	}
	if !available {
		message(m.hwnd, "Ya tienes la versión más reciente de este canal.", 0x40)
		return
	}
	if message(m.hwnd, fmt.Sprintf("Versión instalada: %s. Disponible: %s.\n\nConfirma que también has detenido los servidores iniciados fuera del gestor. ¿Descargar, verificar y reiniciar ahora?", buildVersion, r.Tag), 0x124) != 6 {
		return
	}
	if len(m.runs) != 0 || len(m.startup) != 0 {
		return
	}
	target, err := os.Executable()
	if err != nil {
		message(m.hwnd, err.Error(), 0x10)
		return
	}
	download, stop := context.WithTimeout(context.Background(), 2*time.Minute)
	defer stop()
	path, err := stageRelease(download, r, target)
	if err == nil {
		cmd := exec.Command(path, "--finish-update", target, strconv.Itoa(os.Getpid()))
		err = cmd.Start()
		if err != nil {
			os.RemoveAll(filepath.Dir(path))
		}
	}
	if err != nil {
		message(m.hwnd, err.Error(), 0x10)
		return
	}
	m.exit()
}
