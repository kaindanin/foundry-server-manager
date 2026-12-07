package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestPublishedUpdate(t *testing.T) {
	if os.Getenv("FOUNDRY_RELEASE_TEST") != "1" {
		t.Skip("requiere la prerelease privada de prueba")
	}
	testReleaseTag = "v2.1.901"
	defer func() { testReleaseTag = "" }()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	r, err := lookupRelease(ctx)
	if err != nil { t.Fatal(err) }
	if ok, err := newer(r.Tag); !ok || err != nil { t.Fatalf("versión %s: %v", r.Tag,err) }
	dir := t.TempDir()
	target := filepath.Join(dir,"Gestor-Prueba-Inicial.exe")
	if err := os.WriteFile(target,[]byte("copia inicial"),0600); err != nil { t.Fatal(err) }
	path, err := stageRelease(ctx,r,target)
	if err != nil { t.Fatal(err) }

	parent := exec.Command("cmd.exe","/c","exit","0")
	if err := parent.Start(); err != nil { t.Fatal(err) }
	pid := parent.Process.Pid
	if err := parent.Wait(); err != nil { t.Fatal(err) }
	if err := exec.CommandContext(ctx,path,"--finish-update",target,strconv.Itoa(pid)).Run(); err != nil { t.Fatal(err) }
	cleanup := exec.Command("powershell.exe","-NoProfile","-NonInteractive","-Command",
		"Get-Process | Where-Object { $_.Path -eq $env:FOUNDRY_TEST_EXE } | ForEach-Object { $_.Kill(); $_.WaitForExit() }")
	cleanup.Env = append(os.Environ(),"FOUNDRY_TEST_EXE="+target)
	if err := cleanup.Run(); err != nil { t.Fatal(err) }
	got, err := os.ReadFile(target)
	if err != nil { t.Fatal(err) }
	want,err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got,want) { t.Fatal("El ejecutable de destino no coincide con la release") }
}
