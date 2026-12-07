package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

var kernel = syscall.NewLazyDLL("kernel32.dll")
var createJob = kernel.NewProc("CreateJobObjectW")
var assignJob = kernel.NewProc("AssignProcessToJobObject")
var queryJob = kernel.NewProc("QueryInformationJobObject")
var terminateJob = kernel.NewProc("TerminateJobObject")
var openProcess = kernel.NewProc("OpenProcess")

const noWindow = 0x08000000

type run struct {
	job, supervisor uintptr
	cmd             *exec.Cmd
	log             logBuffer
	stopping        time.Time
	done            chan error
}
type jobCounters struct {
	Time                              [4]int64
	Faults, Total, Active, Terminated uint32
}

func (r *run) active() (uint32, error) {
	var a jobCounters
	ok, _, e := queryJob.Call(r.job, 1, uintptr(unsafe.Pointer(&a)), unsafe.Sizeof(a), 0)
	if ok == 0 {
		return 0, e
	}
	return a.Active, nil
}
func closeRun(r *run) {
	syscall.CloseHandle(syscall.Handle(r.job))
	syscall.CloseHandle(syscall.Handle(r.supervisor))
}
func (r *run) force() error {
	ok, _, e := terminateJob.Call(r.job, 1)
	if ok == 0 {
		return e
	}
	return nil
}
func sysCmd() string { return filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe") }
func ownExe() string { p, _ := os.Executable(); return p }
func launch(folder, batch string) (r *run, err error) {
	h, _, e := createJob.Call(0, 0)
	if h == 0 {
		return nil, e
	}
	r = &run{job: h, done: make(chan error, 1)}
	fail := true
	defer func() {
		if fail {
			syscall.CloseHandle(syscall.Handle(h))
		}
	}()
	r.cmd = exec.Command(ownExe(), "--serve", folder, batch)
	r.cmd.Dir = folder
	r.cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: noWindow, HideWindow: true}
	r.cmd.Stdout = &r.log
	r.cmd.Stderr = &r.log
	r.cmd.WaitDelay = 2 * time.Second
	start, e := r.cmd.StdinPipe()
	if e != nil {
		return nil, e
	}
	if e = r.cmd.Start(); e != nil {
		start.Close()
		return nil, e
	}
	child := r.cmd
	defer func() {
		if fail {
			start.Close()
			child.Process.Kill()
			child.Wait()
		}
	}()
	p, _, e := openProcess.Call(0x0001|0x0100, 0, uintptr(r.cmd.Process.Pid))
	if p == 0 {
		return nil, e
	}
	defer func() {
		if fail {
			syscall.CloseHandle(syscall.Handle(p))
		}
	}()
	ok, _, e := assignJob.Call(h, p)
	if ok == 0 {
		return nil, fmt.Errorf("no se pudo aislar el servidor; no se ha iniciado: %w", e)
	}
	if _, e = start.Write([]byte{1}); e != nil {
		return nil, e
	}
	start.Close()
	r.supervisor = p
	fail = false
	current := r
	go func() {
		e := current.cmd.Wait()
		current.done <- e
	}()
	return r, nil
}
func serve(folder, batch string) int {
	// Wait until the manager places us inside this server's Windows Job.
	var sign [1]byte
	n, e := os.Stdin.Read(sign[:])
	if n != 1 || e != nil || sign[0] != 1 {
		return 1
	}
	p := exec.Command(sysCmd())
	p.Dir = folder
	p.Env = append(os.Environ(), "FOUNDRY_MANAGER_BAT="+filepath.Join(folder, batch))
	p.SysProcAttr = &syscall.SysProcAttr{CreationFlags: noWindow, HideWindow: true, CmdLine: `cmd.exe /d /v:off /s /c ""%FOUNDRY_MANAGER_BAT%""`}
	p.Stdout = os.Stdout
	p.Stderr = os.Stderr
	if e = p.Run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		if e2, ok := e.(*exec.ExitError); ok {
			return e2.ExitCode()
		}
		return 1
	}
	return 0
}
