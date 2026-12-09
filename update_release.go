package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const updateRepo = "kaindanin/foundry-server-manager"
const assetName = "Gestor-Foundry.exe"

var buildVersion = "2.2.0"

type releaseAsset struct {
	Name   string
	Size   int64
	Digest string
}

type releaseInfo struct {
	Tag        string `json:"tag_name"`
	Draft      bool
	Prerelease bool
	Assets     []releaseAsset
}

func versionParts(s string) ([3]int, bool) {
	var v [3]int
	p := strings.Split(strings.TrimPrefix(s, "v"), ".")
	if len(p) < 2 || len(p) > 3 {
		return v, false
	}
	for i, t := range p {
		n, err := strconv.Atoi(t)
		if err != nil || n < 0 || strconv.Itoa(n) != t {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

func newer(tag string) (bool, error) {
	a, ok := versionParts(tag)
	b, valid := versionParts(buildVersion)
	if !ok || !valid {
		return false, fmt.Errorf("versión desconocida: %s", tag)
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i], nil
		}
	}
	return false, nil
}

func releaseRedirect(req *http.Request, via []*http.Request) error {
	h := req.URL.Hostname()
	trusted := h == "github.com" || h == "api.github.com" ||
		h == "release-assets.githubusercontent.com" || h == "objects.githubusercontent.com"
	if req.URL.Scheme != "https" || req.URL.User != nil || (req.URL.Port() != "" && req.URL.Port() != "443") || !trusted || len(via) >= 5 {
		return fmt.Errorf("redirección de GitHub no válida")
	}
	return nil
}

var releaseHTTP = &http.Client{CheckRedirect: releaseRedirect}

func releaseGET(ctx context.Context, address, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "FoundryServerManager/"+buildVersion)
	resp, err := releaseHTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("no se pudo conectar con GitHub: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, releaseHTTPError(resp.StatusCode)
	}
	return resp, nil
}

type releaseHTTPError int

func (e releaseHTTPError) Error() string {
	if e == releaseHTTPError(http.StatusForbidden) || e == releaseHTTPError(http.StatusTooManyRequests) {
		return "GitHub limitó las consultas públicas. Prueba de nuevo más tarde."
	}
	return fmt.Sprintf("GitHub devolvió HTTP %d. Comprueba que el repositorio y la versión sigan disponibles.", int(e))
}

func lookupRelease(ctx context.Context) (releaseInfo, error) {
	var r releaseInfo
	resp, err := releaseGET(ctx, "https://api.github.com/repos/"+updateRepo+"/releases/latest", "application/vnd.github+json")
	if err != nil {
		return r, err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&r); err != nil {
		return r, fmt.Errorf("respuesta de GitHub no válida: %w", err)
	}
	if _, ok := versionParts(r.Tag); !ok || r.Draft || r.Prerelease {
		return r, fmt.Errorf("GitHub no devolvió una versión estable válida")
	}
	return r, nil
}

func stageRelease(ctx context.Context, r releaseInfo, destination string) (string, error) {
	if _, ok := versionParts(r.Tag); !ok || r.Draft || r.Prerelease {
		return "", fmt.Errorf("no se puede descargar una versión no estable")
	}
	for _, a := range r.Assets {
		if a.Name != assetName {
			continue
		}
		if a.Size <= 0 || a.Size > 100<<20 || !strings.HasPrefix(a.Digest, "sha256:") || len(a.Digest) != 71 {
			return "", fmt.Errorf("el ejecutable publicado carece de tamaño o SHA-256 válido")
		}
		if _, err := hex.DecodeString(a.Digest[7:]); err != nil {
			return "", fmt.Errorf("el SHA-256 anunciado no es válido")
		}
		dir, err := os.MkdirTemp(filepath.Dir(destination), ".foundry-update-")
		if err != nil {
			return "", err
		}
		keep := false
		defer func() {
			if !keep {
				os.RemoveAll(dir)
			}
		}()
		path := filepath.Join(dir, assetName)
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
		if err != nil {
			return "", err
		}
		hash := sha256.New()
		address := "https://github.com/" + updateRepo + "/releases/download/" + r.Tag + "/" + assetName
		resp, err := releaseGET(ctx, address, "application/octet-stream")
		if err == nil {
			_, err = io.Copy(io.MultiWriter(f, hash), io.LimitReader(resp.Body, a.Size+1))
			resp.Body.Close()
		}
		closeErr := f.Close()
		if err != nil {
			return "", err
		}
		if closeErr != nil {
			return "", closeErr
		}
		info, err := os.Stat(path)
		if err != nil || info.Size() != a.Size || "sha256:"+hex.EncodeToString(hash.Sum(nil)) != a.Digest {
			return "", fmt.Errorf("la descarga no coincide con la versión publicada")
		}
		keep = true
		return path, nil
	}
	return "", fmt.Errorf("falta el archivo %s en la versión publicada", assetName)
}
