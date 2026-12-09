package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const updateRepo = "kaindanin/foundry-server-manager"
const assetName = "Gestor-Foundry.exe"

// The isolated test build selects a single prerelease by tag at build time.
var buildVersion = "2.1"
var testReleaseTag string

type releaseInfo struct {
	Tag string `json:"tag_name"`
	Draft bool
	Prerelease bool
	Assets []struct {
		Name string
		ID int64
		Size int64
		Digest string
	}
}

func versionParts(s string) ([3]int, bool) {
	var v [3]int
	p := strings.Split(strings.TrimPrefix(s, "v"), ".")
	if len(p) < 2 || len(p) > 3 { return v, false }
	for i, t := range p {
		n, err := strconv.Atoi(t)
		if err != nil || n < 0 || strconv.Itoa(n) != t { return v, false }
		v[i] = n
	}
	return v, true
}

func newer(tag string) (bool,error) {
	a, ok := versionParts(tag)
	b, valid := versionParts(buildVersion)
	if !ok || !valid { return false, fmt.Errorf("Versión desconocida: %s", tag) }
	for i := range a {
		if a[i] != b[i] { return a[i] > b[i], nil }
	}
	return false,nil
}

var releaseHTTP = &http.Client{
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) >= 5 {
			return fmt.Errorf("Redirección de GitHub no válida")
		}
		req.Header.Del("Authorization")
		return nil
	},
}

func github(ctx context.Context, token, path, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/"+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", accept)
	resp, err := releaseHTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("No se pudo conectar con GitHub")
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, releaseHTTPError(resp.StatusCode)
	}
	return resp, nil
}

type releaseHTTPError int

func (e releaseHTTPError) Error() string {
	return fmt.Sprintf("GitHub devolvió HTTP %d. Comprueba el acceso de lectura y que la release exista.", int(e))
}

func lookupRelease(ctx context.Context, token string) (releaseInfo,error) {
	var r releaseInfo
	path := "repos/"+updateRepo+"/releases/"
	if testReleaseTag == "" { path += "latest" } else { path += "tags/"+url.PathEscape(testReleaseTag) }
	resp, err := github(ctx, token, path, "application/vnd.github+json")
	if err != nil {
		return r, err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&r); err != nil {
		return r, err
	}
	if r.Draft || (testReleaseTag == "" && r.Prerelease) || (testReleaseTag != "" && (!r.Prerelease || r.Tag != testReleaseTag)) { return r,fmt.Errorf("Release fuera del canal seleccionado") }
	return r,nil
}

func stageRelease(ctx context.Context, r releaseInfo, destination, token string) (string,error) {
	for _, a := range r.Assets {
		if a.Name != assetName { continue }
		if a.ID <= 0 || a.Size <= 0 || a.Size > 100<<20 || !strings.HasPrefix(a.Digest,"sha256:") || len(a.Digest)!=71 { return "",fmt.Errorf("El ejecutable publicado carece de tamaño o SHA-256 válido") }
		dir, err := os.MkdirTemp(filepath.Dir(destination),".foundry-update-")
		if err != nil { return "",err }
		keep := false
		defer func(){ if !keep { os.RemoveAll(dir) } }()
		path := filepath.Join(dir,assetName)
		f, err := os.OpenFile(path,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0700)
		if err != nil { return "",err }
		hash := sha256.New()
		resp, err := github(ctx, token, fmt.Sprintf("repos/%s/releases/assets/%d", updateRepo, a.ID), "application/octet-stream")
		if err == nil {
			_, err = io.Copy(io.MultiWriter(f, hash), io.LimitReader(resp.Body, a.Size+1))
			resp.Body.Close()
		}
		closeErr := f.Close()
		if err != nil { return "",err }
		if closeErr != nil { return "",closeErr }
		info,err := os.Stat(path)
		if err != nil || info.Size()!=a.Size || "sha256:"+hex.EncodeToString(hash.Sum(nil))!=a.Digest { return "",fmt.Errorf("La descarga no coincide con la release") }
		keep = true
		return path,nil
	}
	return "",fmt.Errorf("Falta el archivo %s en la release",assetName)
}

// Run in the staged executable so the original can exit and release its image.
func finishUpdate(destination string, parent string) error {
	id,err := strconv.ParseUint(parent,10,32)
	if err != nil { return err }
	handle,err := syscall.OpenProcess(0x00100000,false,uint32(id))
	if err == nil {
		result,waitErr := syscall.WaitForSingleObject(handle,30000)
		syscall.CloseHandle(handle)
		if waitErr != nil || result != 0 { return fmt.Errorf("El gestor anterior sigue abierto") }
	} else if err != syscall.Errno(87) { return err }
	source,err := os.Executable()
	if err != nil { return err }
	f,err := os.Open(source)
	if err != nil { return err }
	defer f.Close()
	tmp,err := os.CreateTemp(filepath.Dir(destination),".foundry-swap-*.tmp")
	if err != nil { return err }
	defer os.Remove(tmp.Name())
	_,err = io.Copy(tmp,f)
	closeErr := tmp.Close()
	if err != nil { return err }
	if closeErr != nil { return closeErr }
	if err=os.Rename(tmp.Name(),destination); err!=nil { return err }
	return exec.Command(destination).Start()
}

func init() {
	if len(os.Args)==4 && os.Args[1]=="--finish-update" {
		if err:=finishUpdate(os.Args[2],os.Args[3]); err!=nil { message(0,err.Error(),0x10); os.Exit(1) }
		os.Exit(0)
	}
}

func (m *manager) openUpdates() {
	if len(m.runs)!=0 || len(m.startup)!=0 || !m.startupPlanned { message(m.hwnd,"Detén los servidores y espera a que termine el escaneo o el arranque automático.",0x40); return }
	if m.updateAuth != nil {
		message(m.hwnd, "Completa la autorización en el navegador.", 0x40)
		return
	}
	token, err := readUpdateCredential()
	if err != nil {
		message(m.hwnd, err.Error(), 0x10)
		return
	}
	if token == "" {
		m.authorizeUpdates()
		return
	}
	ctx,cancel := context.WithTimeout(context.Background(),20*time.Second)
	r,err := lookupRelease(ctx, token)
	cancel()
	if err == releaseHTTPError(http.StatusUnauthorized) {
		m.authorizeUpdates()
		return
	}
	if err!=nil { message(m.hwnd,err.Error(),0x10); return }
	available,err := newer(r.Tag)
	if err!=nil { message(m.hwnd,err.Error(),0x10); return }
	if !available { message(m.hwnd,"Ya tienes la versión más reciente de este canal.",0x40); return }
	if message(m.hwnd,fmt.Sprintf("Versión instalada: %s. Disponible: %s.\n\nConfirma que también has detenido los servidores iniciados fuera del gestor. ¿Descargar, verificar y reiniciar ahora?",buildVersion,r.Tag),0x124)!=6 { return }
	if len(m.runs)!=0 || len(m.startup)!=0 { return }
	target,err := os.Executable()
	if err!=nil { message(m.hwnd,err.Error(),0x10); return }
	download,stop := context.WithTimeout(context.Background(),2*time.Minute)
	defer stop()
	path,err := stageRelease(download,r,target,token)
	if err==nil {
		cmd:=exec.Command(path,"--finish-update",target,strconv.Itoa(os.Getpid()))
		err=cmd.Start()
		if err!=nil { os.RemoveAll(filepath.Dir(path)) }
	}
	if err!=nil { message(m.hwnd,err.Error(),0x10); return }
	m.exit()
}
