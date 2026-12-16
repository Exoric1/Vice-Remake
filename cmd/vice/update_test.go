// cmd/vice/update_test.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package main

import (
	"archive/zip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestRemakeVersionCompare(t *testing.T) {
	tests := []struct {
		latest, current string
		want            bool
	}{
		{"v2026.12.16", "v2026.12.15", true},
		{"v2026.12.16", "v2026.12.16", false},
		{"v2026.12.15", "v2026.12.16", false},
		{"v2026.12.16.1", "v2026.12.16", true},
		{"v2027.1.1", "v2026.12.31", true},
		{"v2026.12.16", "dev", false},
	}
	for _, tc := range tests {
		if got := isNewerRemakeVersion(tc.latest, tc.current); got != tc.want {
			t.Errorf("isNewerRemakeVersion(%q, %q) = %v, want %v", tc.latest, tc.current, got, tc.want)
		}
	}
}

func TestSelectRemakeUpdate(t *testing.T) {
	releases := []remakeRelease{
		{
			TagName:    "v2026.12.16",
			Prerelease: false,
			CreatedAt:  time.Now(),
			Assets: []remakeAsset{
				{Name: "Vice-Remake-macOS.dmg", BrowserDownloadURL: "https://example.com/a.dmg"},
				{Name: "Vice-Remake-macOS.zip", BrowserDownloadURL: "https://example.com/a.zip"},
				{Name: "vice.exe", BrowserDownloadURL: "https://example.com/vice.exe"},
			},
		},
		{
			TagName:    "v2026.12.17-beta",
			Prerelease: true,
			Assets:     []remakeAsset{{Name: "Vice-Remake-macOS.zip", BrowserDownloadURL: "https://example.com/beta.zip"}},
		},
		{
			TagName:    "v2026.12.18",
			Prerelease: false,
			Assets:     []remakeAsset{{Name: "vice.exe", BrowserDownloadURL: "https://example.com/new.exe"}},
		},
	}

	update := selectAvailableRemakeUpdate(releases, "v2026.12.15")
	if update == nil {
		t.Fatal("expected an update")
	}
	if update.Tag != "v2026.12.16" || update.AssetName != "Vice-Remake-macOS.zip" ||
		update.AssetURL != "https://example.com/a.zip" {
		t.Fatalf("unexpected update: %+v", update)
	}
	if selectAvailableRemakeUpdate(releases, "v2026.12.16") != nil {
		t.Error("update should not be offered when already current")
	}
}

func TestFetchRemakeReleases(t *testing.T) {
	oldBase := remakeAPIBaseURL
	defer func() { remakeAPIBaseURL = oldBase }()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/"+remakeRepoSlug()+"/releases" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode([]remakeRelease{{
			TagName: "v2026.12.16",
			Assets:  []remakeAsset{{Name: "Vice-Remake-macOS.zip", BrowserDownloadURL: "https://example.com/a.zip"}},
		}})
	}))
	defer server.Close()
	remakeAPIBaseURL = server.URL

	releases, err := fetchRemakeReleases(server.Client())
	if err != nil {
		t.Fatalf("fetchRemakeReleases: %v", err)
	}
	if len(releases) != 1 || releases[0].TagName != "v2026.12.16" {
		t.Fatalf("unexpected releases: %+v", releases)
	}
}

func makeTestUpdateZip(t *testing.T, entries map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "update.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, contents := range entries {
		hdr := &zip.FileHeader{Name: name, Method: zip.Deflate}
		if filepath.Base(name) == "vice" {
			hdr.SetMode(0o755)
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(contents)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestExtractMacUpdateZip(t *testing.T) {
	zipPath := makeTestUpdateZip(t, map[string]string{
		"Vice.app/Contents/Info.plist":      "plist",
		"Vice.app/Contents/MacOS/vice":      "binary",
		"Vice.app/Contents/Resources/a.txt": "resource",
	})
	dest := filepath.Join(t.TempDir(), "extract")
	appPath, err := extractMacUpdateZip(zipPath, dest)
	if err != nil {
		t.Fatalf("extractMacUpdateZip: %v", err)
	}
	if filepath.Base(appPath) != "Vice.app" {
		t.Errorf("app path: %s", appPath)
	}
	exePath := filepath.Join(appPath, "Contents", "MacOS", "vice")
	info, err := os.Stat(exePath)
	if err != nil {
		t.Fatalf("stat extracted binary: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode()&0o111 == 0 {
		t.Errorf("extracted binary is not executable: %v", info.Mode())
	}

	badZip := makeTestUpdateZip(t, map[string]string{
		"../evil": "bad",
	})
	if _, err := extractMacUpdateZip(badZip, filepath.Join(t.TempDir(), "bad")); err == nil {
		t.Error("expected unsafe archive to be rejected")
	}
}

func TestWriteMacUpdateScript(t *testing.T) {
	tmpDir := t.TempDir()
	script, err := writeMacUpdateScript(tmpDir, "/Applications/Vice.app", "/tmp/new/Vice.app", 1234)
	if err != nil {
		t.Fatalf("writeMacUpdateScript: %v", err)
	}
	data, err := os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"BUNDLE='/Applications/Vice.app'", "NEW_APP='/tmp/new/Vice.app'", "PID=1234", "fix-permissions.applescript", "/bin/open"} {
		if !contains(text, want) {
			t.Errorf("script missing %q", want)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
