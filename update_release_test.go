package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func withReleaseFixture(t *testing.T, meta releaseInfo, file []byte) *int {
	t.Helper()
	prev := releaseHTTP
	t.Cleanup(func() { releaseHTTP = prev })
	metadata, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	releaseHTTP = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("an update must never send credentials")
		}
		var data []byte
		switch r.URL.String() {
		case "https://api.github.com/repos/" + updateRepo + "/releases/latest":
			data = metadata
		case "https://github.com/" + updateRepo + "/releases/download/" + meta.Tag + "/" + assetName:
			data = file
		default:
			return nil, fmt.Errorf("unexpected update URL: %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(data)), Request: r}, nil
	})}
	return &calls
}

func TestPublicDownloadWithoutAuthorization(t *testing.T) {
	payload := []byte("controlled release asset")
	r := releaseInfo{Tag: "v2.2.1", Assets: []releaseAsset{{Name: assetName, Size: int64(len(payload)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(payload))}}}
	calls := withReleaseFixture(t, r, payload)
	lookup, err := lookupRelease(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if planned, err := newer(lookup.Tag); !planned || err != nil {
		t.Fatalf("latest not offered: %v", err)
	}
	target := filepath.Join(t.TempDir(), assetName)
	path, err := stageRelease(context.Background(), lookup, target)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, payload) || *calls != 2 {
		t.Fatalf("wrong staged bytes or request count: %d %v", *calls, err)
	}
}

func TestRejectsPublicPayloadWithWrongDigestAndLeavesNoFile(t *testing.T) {
	payload := []byte("controlled release asset")
	r := releaseInfo{Tag: "v2.2.1", Assets: []releaseAsset{{Name: assetName, Size: int64(len(payload)), Digest: "sha256:" + strings.Repeat("0", 64)}}}
	withReleaseFixture(t, r, payload)
	d := t.TempDir()
	if _, err := stageRelease(context.Background(), r, filepath.Join(d, assetName)); err == nil {
		t.Fatal("accepted wrong digest")
	}
	o, err := os.ReadDir(d)
	if err != nil || len(o) != 0 {
		t.Fatalf("staging files left on failure: %v %v", o, err)
	}
}

func TestRejectsDraftAndPrerelease(t *testing.T) {
	for _, r := range []releaseInfo{{Tag: "v2.2.1", Draft: true}, {Tag: "v2.2.1", Prerelease: true}, {Tag: "../unexpected"}} {
		withReleaseFixture(t, r, nil)
		if _, err := lookupRelease(context.Background()); err == nil {
			t.Fatalf("accepted non-stable release: %+v", r)
		}
	}
}

func TestPublicAssetRedirectsStayOnGitHubHTTPS(t *testing.T) {
	for _, s := range []string{"http://github.com", "https://github.example", "https://github.com:444", "https://u@github.com", "https://api.github.com.evil.example"} {
		u, err := url.Parse(s)
		if err != nil {
			t.Fatal(err)
		}
		if releaseRedirect(&http.Request{URL: u}, nil) == nil {
			t.Fatalf("unexpected redirect accepted: %s", s)
		}
	}
	for _, s := range []string{"https://release-assets.githubusercontent.com", "https://objects.githubusercontent.com", "https://github.com"} {
		u, err := url.Parse(s)
		if err != nil {
			t.Fatal(err)
		}
		if err := releaseRedirect(&http.Request{URL: u}, nil); err != nil {
			t.Fatal(err)
		}
	}
}
