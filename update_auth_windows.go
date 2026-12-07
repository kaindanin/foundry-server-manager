package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Set at build time to the public client ID of the private GitHub App.
var githubAppClientID string

type deviceAuthorization struct {
	DeviceCode string `json:"device_code"`
	UserCode string `json:"user_code"`
	ExpiresIn int `json:"expires_in"`
	Interval int `json:"interval"`
	Token string `json:"access_token"`
	Error string `json:"error"`
}

func deviceRequest(ctx context.Context, endpoint string, form url.Values) (deviceAuthorization, error) {
	var result deviceAuthorization
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://github.com/login/"+endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return result, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("Accept", "application/json")
	client := http.Client{
		Timeout: 15*time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(request)
	if err != nil {
		return result, fmt.Errorf("No se pudo conectar con GitHub para autorizar el gestor")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return result, fmt.Errorf("GitHub devolvió HTTP %d durante la autorización", resp.StatusCode)
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 32<<10)).Decode(&result)
	return result, err
}

func waitDeviceAuthorization(ctx context.Context, device deviceAuthorization) (string, error) {
	interval := time.Duration(device.Interval)*time.Second
	form := url.Values{
		"client_id": {githubAppClientID},
		"device_code": {device.DeviceCode},
		"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"},
	}
	timer := time.NewTimer(interval)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("Ha caducado el código de autorización de GitHub")
		case <-timer.C:
		}
		result, err := deviceRequest(ctx, "oauth/access_token", form)
		if err != nil {
			return "", err
		}
		switch result.Error {
		case "authorization_pending":
		case "slow_down":
			interval += 5*time.Second
		case "access_denied":
			return "", fmt.Errorf("Se canceló la autorización en GitHub")
		case "", "expired_token":
			if result.Token != "" && result.Error == "" {
				return result.Token, nil
			}
			return "", fmt.Errorf("GitHub no entregó una credencial válida")
		default:
			return "", fmt.Errorf("GitHub rechazó la autorización del gestor")
		}
		timer.Reset(interval)
	}
}

func (m *manager) authorizeUpdates() {
	if githubAppClientID == "" {
		message(m.hwnd, "Esta compilación todavía necesita el identificador público de la GitHub App del actualizador.", 0x40)
		return
	}
	device, err := deviceRequest(context.Background(), "device/code", url.Values{"client_id": {githubAppClientID}})
	if err != nil {
		message(m.hwnd, err.Error(), 0x10)
		return
	}
	if device.Error != "" || device.UserCode == "" || device.DeviceCode == "" || device.ExpiresIn <= 0 || device.ExpiresIn > 1800 || device.Interval <= 0 || device.Interval > 60 {
		message(m.hwnd, "GitHub no generó un código válido. Comprueba que la GitHub App tenga habilitado el flujo de dispositivo.", 0x10)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(device.ExpiresIn)*time.Second)
	if message(m.hwnd, "Introduce este código en GitHub para autorizar al gestor: "+device.UserCode+"\n\n¿Abrir el navegador?", 0x124) != 6 {
		cancel()
		return
	}
	const address = "https://github.com/login/device"
	verb, target := wide("open"), wide(address)
	result, _, _ := shell.NewProc("ShellExecuteW").Call(m.hwnd, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, 1)
	runtime.KeepAlive(verb)
	runtime.KeepAlive(target)
	if int32(result) <= 32 {
		message(m.hwnd, "Abre "+address+" e introduce el código "+device.UserCode+".", 0x40)
	}
	done := make(chan error, 1)
	m.updateAuth = done
	go func() {
		defer cancel()
		token, err := waitDeviceAuthorization(ctx, device)
		if err == nil {
			check, stop := context.WithTimeout(context.Background(), 20*time.Second)
			defer stop()
			var response *http.Response
			response, err = github(check, token, "repos/"+updateRepo+"/releases?per_page=1", "application/vnd.github+json")
			if err == nil {
				response.Body.Close()
				err = writeUpdateCredential(token)
			}
		}
		done <- err
	}()
}

const updateCredentialType = 1 // CRED_TYPE_GENERIC

type winCredential struct {
	Flags, Type uint32
	TargetName, Comment *uint16
	LastWritten syscall.Filetime
	BlobSize uint32
	Blob *byte
	Persist, AttributeCount uint32
	Attributes uintptr
	TargetAlias, UserName *uint16
}

var credentialDLL = syscall.NewLazyDLL("advapi32.dll")

func credentialTarget() *uint16 {
	return wide("FoundryManager/GitHub/"+updateRepo+"/"+githubAppClientID)
}

func readUpdateCredential() (string, error) {
	if githubAppClientID == "" {
		return "", nil
	}
	target := credentialTarget()
	var cred *winCredential
	ok, _, err := credentialDLL.NewProc("CredReadW").Call(uintptr(unsafe.Pointer(target)), updateCredentialType, 0, uintptr(unsafe.Pointer(&cred)))
	runtime.KeepAlive(target)
	if ok == 0 {
		if err == syscall.Errno(1168) { // ERROR_NOT_FOUND
			return "", nil
		}
		return "", fmt.Errorf("No se pudo leer la credencial de GitHub en Windows: %w", err)
	}
	defer credentialDLL.NewProc("CredFree").Call(uintptr(unsafe.Pointer(cred)))
	return string(unsafe.Slice(cred.Blob, int(cred.BlobSize))), nil
}

func writeUpdateCredential(token string) error {
	blob := []byte(token)
	cred := winCredential{
		Type: updateCredentialType,
		TargetName: credentialTarget(),
		BlobSize: uint32(len(blob)),
		Blob: &blob[0],
		Persist: 2, // CRED_PERSIST_LOCAL_MACHINE, scoped to the current Windows user
		UserName: wide("GitHub"),
	}
	ok, _, err := credentialDLL.NewProc("CredWriteW").Call(uintptr(unsafe.Pointer(&cred)), 0)
	runtime.KeepAlive(cred)
	if ok == 0 {
		return fmt.Errorf("No se pudo guardar la credencial de GitHub en Windows: %w", err)
	}
	return nil
}
