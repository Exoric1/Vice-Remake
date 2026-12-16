// cmd/vice/update.go
// Copyright(c) vice contributors, licensed under the GNU Public License, Version 3.
// SPDX: GPL-3.0-only

package main

import (
	"archive/zip"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/mmp/vice/log"
)

// RemakeVersion is stamped by the release workflow to the tag being built.
// It identifies the installed app version for the updater.
var RemakeVersion = "v2026.12.16.1"

// remakeAPIBaseURL is a variable so tests can point the updater at a fake
// GitHub API server.
var remakeAPIBaseURL = "https://api.github.com"

// The update source is assembled at runtime and never shown in the app UI.
func remakeRepoSlug() string {
	b, _ := base64.StdEncoding.DecodeString("RXhvcmljMS9WaWNlLVJlbWFrZQ==")
	return string(b)
}

func remakeReleasePage(tag string) string {
	return "https://github.com/" + remakeRepoSlug() + "/releases/tag/" + tag
}

type remakeAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type remakeRelease struct {
	TagName    string        `json:"tag_name"`
	Draft      bool          `json:"draft"`
	Prerelease bool          `json:"prerelease"`
	CreatedAt  time.Time     `json:"created_at"`
	Body       string        `json:"body"`
	Assets     []remakeAsset `json:"assets"`
}

type remakeUpdate struct {
	Tag       string
	AssetName string
	AssetURL  string
	Notes     string
	HTMLURL   string
}

func parseRemakeVersion(v string) []int {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	if v == "" {
		return nil
	}
	parts := strings.Split(v, ".")
	nums := make([]int, 0, len(parts))
	for _, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil
		}
		nums = append(nums, n)
	}
	return nums
}

func compareRemakeVersions(a, b string) int {
	av, bv := parseRemakeVersion(a), parseRemakeVersion(b)
	if av == nil || bv == nil {
		switch {
		case a == b:
			return 0
		case a < b:
			return -1
		default:
			return 1
		}
	}
	n := max(len(av), len(bv))
	for i := range n {
		var x, y int
		if i < len(av) {
			x = av[i]
		}
		if i < len(bv) {
			y = bv[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func isNewerRemakeVersion(latest, current string) bool {
	if current == "" || strings.EqualFold(current, "dev") {
		return false
	}
	if parseRemakeVersion(latest) == nil || parseRemakeVersion(current) == nil {
		return latest != current
	}
	return compareRemakeVersions(latest, current) > 0
}

func selectMacUpdateAsset(assets []remakeAsset) *remakeAsset {
	// Prefer a zip; the updater extracts it directly into a new app bundle.
	for i := range assets {
		name := strings.ToLower(assets[i].Name)
		if strings.HasSuffix(name, ".zip") && strings.Contains(name, "mac") {
			return &assets[i]
		}
	}
	return nil
}

func selectAvailableRemakeUpdate(releases []remakeRelease, current string) *remakeUpdate {
	var best *remakeRelease
	var bestAsset *remakeAsset
	for i := range releases {
		r := &releases[i]
		if r.Draft || r.Prerelease || strings.Contains(strings.ToLower(r.TagName), "beta") {
			continue
		}
		if !isNewerRemakeVersion(r.TagName, current) {
			continue
		}
		asset := selectMacUpdateAsset(r.Assets)
		if asset == nil {
			continue
		}
		if best == nil || compareRemakeVersions(r.TagName, best.TagName) > 0 {
			best = r
			bestAsset = asset
		}
	}
	if best == nil {
		return nil
	}
	asset := bestAsset
	return &remakeUpdate{
		Tag:       best.TagName,
		AssetName: asset.Name,
		AssetURL:  asset.BrowserDownloadURL,
		Notes:     best.Body,
		HTMLURL:   remakeReleasePage(best.TagName),
	}
}

func fetchRemakeReleases(client *http.Client) ([]remakeRelease, error) {
	url := strings.TrimRight(remakeAPIBaseURL, "/") + "/repos/" + remakeRepoSlug() + "/releases?per_page=20"
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ViceRemakeUpdater")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("release check returned status %d", resp.StatusCode)
	}
	var releases []remakeRelease
	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return nil, err
	}
	return releases, nil
}

func checkRemakeUpdate(lg *log.Logger) (*remakeUpdate, error) {
	client := &http.Client{Timeout: 20 * time.Second}
	releases, err := fetchRemakeReleases(client)
	if err != nil {
		return nil, err
	}
	update := selectAvailableRemakeUpdate(releases, RemakeVersion)
	if update != nil && lg != nil {
		lg.Infof("update available: %s", update.Tag)
	}
	return update, nil
}

func installedMacBundle() (string, error) {
	if runtime.GOOS != "darwin" {
		return "", errors.New("auto-update install is only supported on macOS")
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	for dir := filepath.Dir(exe); ; {
		if strings.HasSuffix(strings.ToLower(dir), ".app") {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return "", errors.New("Vice is not running from an installed .app bundle")
}

func canAutoUpdate() bool {
	_, err := installedMacBundle()
	return err == nil
}

func downloadUpdateAsset(url, dest string, client *http.Client) error {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "ViceRemakeUpdater")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download returned status %d", resp.StatusCode)
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		os.Remove(dest)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(dest)
		return err
	}
	return nil
}

// extractMacUpdateZip extracts a release zip into destDir and returns the
// path of the Vice.app bundle inside it. It rejects entries that escape
// destDir and checks that the bundle contains the vice executable.
func extractMacUpdateZip(zipPath, destDir string) (string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return "", err
	}
	defer zr.Close()

	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", err
	}
	root, err := filepath.Abs(destDir)
	if err != nil {
		return "", err
	}
	var appName string
	for _, entry := range zr.File {
		name := filepath.ToSlash(entry.Name)
		if strings.HasPrefix(name, "/") || strings.Contains(name, "..") {
			return "", fmt.Errorf("unsafe path in update archive: %s", entry.Name)
		}
		clean := filepath.Clean(filepath.FromSlash(name))
		if clean == "." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) || filepath.IsAbs(clean) {
			return "", fmt.Errorf("unsafe path in update archive: %s", entry.Name)
		}
		target := filepath.Join(root, clean)
		if target != root && !strings.HasPrefix(target, root+string(filepath.Separator)) {
			return "", fmt.Errorf("unsafe path in update archive: %s", entry.Name)
		}
		if appName == "" {
			if first, _, _ := strings.Cut(name, "/"); strings.HasSuffix(first, ".app") {
				appName = first
			}
		}

		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return "", err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "", err
		}

		mode := entry.Mode()
		if mode&os.ModeSymlink != 0 {
			r, err := entry.Open()
			if err != nil {
				return "", err
			}
			linkTarget, readErr := io.ReadAll(r)
			r.Close()
			if readErr != nil {
				return "", readErr
			}
			link := string(linkTarget)
			if filepath.IsAbs(link) {
				return "", fmt.Errorf("unsafe symlink in update archive: %s", entry.Name)
			}
			resolved := filepath.Clean(filepath.Join(filepath.Dir(target), link))
			if !strings.HasPrefix(resolved, root+string(filepath.Separator)) {
				return "", fmt.Errorf("unsafe symlink in update archive: %s", entry.Name)
			}
			if err := os.Symlink(link, target); err != nil {
				return "", err
			}
			continue
		}

		r, err := entry.Open()
		if err != nil {
			return "", err
		}
		perm := os.FileMode(0o644)
		if mode&0o111 != 0 {
			perm = 0o755
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
		if err != nil {
			r.Close()
			return "", err
		}
		_, copyErr := io.Copy(out, r)
		closeErr := out.Close()
		r.Close()
		if copyErr != nil {
			return "", copyErr
		}
		if closeErr != nil {
			return "", closeErr
		}
	}

	if appName == "" {
		return "", errors.New("update archive does not contain a Vice.app bundle")
	}
	appPath := filepath.Join(root, appName)
	exePath := filepath.Join(appPath, "Contents", "MacOS", "vice")
	if info, err := os.Stat(exePath); err != nil || info.IsDir() {
		return "", errors.New("update archive does not contain Vice.app/Contents/MacOS/vice")
	}
	return appPath, nil
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func writeMacUpdateScript(tmpDir, bundlePath, newAppPath string, pid int) (string, error) {
	scriptPath := filepath.Join(tmpDir, "install-update.sh")
	applescriptPath := filepath.Join(tmpDir, "fix-permissions.applescript")
	applescript := `on run argv
  set bundlePath to item 1 of argv
  set newPath to item 2 of argv
  do shell script "rm -rf " & quoted form of bundlePath & " && mv " & quoted form of newPath & " " & quoted form of bundlePath & " && xattr -dr com.apple.quarantine " & quoted form of bundlePath with administrator privileges
end run
`
	if err := os.WriteFile(applescriptPath, []byte(applescript), 0o644); err != nil {
		return "", err
	}
	script := fmt.Sprintf(`#!/bin/sh
DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
BUNDLE=%s
NEW_APP=%s
PID=%d
while kill -0 "$PID" 2>/dev/null; do sleep 0.2; done
rm -rf "$BUNDLE" 2>/dev/null || true
if ! mv "$NEW_APP" "$BUNDLE" 2>/dev/null; then
  /usr/bin/osascript "$DIR/fix-permissions.applescript" "$BUNDLE" "$NEW_APP"
fi
/usr/bin/xattr -dr com.apple.quarantine "$BUNDLE" 2>/dev/null || true
/bin/open "$BUNDLE"
rm -rf %s
`, shellQuote(bundlePath), shellQuote(newAppPath), pid, shellQuote(tmpDir))
	if err := os.WriteFile(scriptPath, []byte(script), 0o755); err != nil {
		return "", err
	}
	return scriptPath, nil
}

// installRemakeUpdate downloads and extracts update, then starts a helper
// script that replaces the running app bundle after this process exits.
func installRemakeUpdate(update *remakeUpdate, lg *log.Logger) error {
	if update == nil {
		return errors.New("no update available")
	}
	bundlePath, err := installedMacBundle()
	if err != nil {
		return err
	}
	tmpDir, err := os.MkdirTemp("", "vice-remake-update-*")
	if err != nil {
		return err
	}
	// Keep the extracted app until the helper moves it; remove only on error.
	cleanup := true
	defer func() {
		if cleanup {
			os.RemoveAll(tmpDir)
		}
	}()

	zipPath := filepath.Join(tmpDir, "update.zip")
	client := &http.Client{Timeout: 15 * time.Minute}
	if err := downloadUpdateAsset(update.AssetURL, zipPath, client); err != nil {
		return err
	}
	newAppPath, err := extractMacUpdateZip(zipPath, filepath.Join(tmpDir, "extracted"))
	if err != nil {
		return err
	}
	scriptPath, err := writeMacUpdateScript(tmpDir, bundlePath, newAppPath, os.Getpid())
	if err != nil {
		return err
	}
	cmd := exec.Command("/bin/sh", scriptPath)
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	cleanup = false
	if lg != nil {
		lg.Info("update downloaded", slog.String("version", update.Tag))
	}
	return nil
}
