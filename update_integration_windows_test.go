package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestVerifiedPayloadReplacesPortableCopy(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, assetName)
	src := filepath.Join(dir, "staged.exe")
	if err := os.WriteFile(target, []byte("existing program"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("new program"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := replaceExecutable(src, target); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(target)
	if err != nil || string(out) != "new program" {
		t.Fatalf("copy not replaced: %q, %v", out, err)
	}
}

func TestPublishedPublicUpdate(t *testing.T) {
	if os.Getenv("FOUNDRY_PUBLIC_RELEASE_TEST") != "1" {
		t.Skip("requiere acceso a la release pública")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	r, err := lookupRelease(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if r.Tag != "v"+buildVersion {
		t.Fatalf("esperada v%s, disponible %s", buildVersion, r.Tag)
	}
	d := t.TempDir()
	dst := filepath.Join(d, "Gestor-prueba.exe")
	if err := os.WriteFile(dst, []byte("copia portátil anterior"), 0600); err != nil {
		t.Fatal(err)
	}
	stage, err := stageRelease(ctx, r, dst)
	if err != nil {
		t.Fatal(err)
	}
	if err := replaceExecutable(stage, dst); err != nil {
		t.Fatal(err)
	}
	a, err := os.ReadFile(stage)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(dst)
	if err != nil || !bytes.Equal(a, b) {
		t.Fatalf("la copia final no coincide: %v", err)
	}
	t.Logf("%s descargada y verificada sin credenciales: %d bytes", r.Tag, len(a))
}
