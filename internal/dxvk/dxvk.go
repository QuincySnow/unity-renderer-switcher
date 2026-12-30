package dxvk

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"unity-renderer-switcher/internal/fsutil"
	"unity-renderer-switcher/internal/shortcut"
	"unity-renderer-switcher/internal/unity"
)

type DLLHash struct {
	Name string
	Sum  string
}

var DefaultHashes = []DLLHash{
	{Name: "d3d11.dll", Sum: "6ddc278ea2cab3bc86ccbc82d3d71f38a8c9acc5f5068e3cce8b5ec0f7db761a"},
	{Name: "dxgi.dll", Sum: "eeada6e931a810333c8888dc7eea7195c7ed735ec8f7cebbbb9ff6eac26e401"},
}

const (
	dxvkLatestReleaseURL = "https://api.github.com/repos/doitsujin/dxvk/releases/latest"
	ManifestFile         = ".unity-renderer-dxvk.json"
	maxDXVKDownload      = 256 << 20
	maxDXVKUnpacked      = 512 << 20
	maxDXVKFile          = 128 << 20
)

var dxvkHTTPClient = &http.Client{Timeout: 3 * time.Minute}

type dxvkRelease struct {
	Tag         string
	AssetName   string
	DownloadURL string
	Digest      string
}

type Manifest struct {
	Version                        string            `json:"version,omitempty"`
	Files                          map[string]string `json:"files"`
	Shortcut                       string            `json:"shortcut,omitempty"`
	ShortcutDir                    string            `json:"shortcut_dir,omitempty"` // empty means the manifest directory
	LaunchArgs                     []string          `json:"launch_args,omitempty"`
	DisableFullscreenOptimizations bool              `json:"disable_fullscreen_optimizations,omitempty"`
}

// ShortcutDirectory returns the folder holding this tool's launch shortcut.
func (m Manifest) ShortcutDirectory(manifestDir string) string {
	if m.ShortcutDir != "" {
		return m.ShortcutDir
	}
	return manifestDir
}

func InstallLatest(gameDir, exePath string) error {
	return installDXVK(context.Background(), dxvkHTTPClient, dxvkLatestReleaseURL, gameDir, exePath)
}

func fetchLatestDXVK(ctx context.Context, client *http.Client, apiURL string) (dxvkRelease, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return dxvkRelease{}, err
	}
	req.Header.Set("User-Agent", "unity-renderer-switcher")
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		return dxvkRelease{}, fmt.Errorf("请求 GitHub 失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		msg := strings.TrimSpace(string(body))
		if msg != "" {
			return dxvkRelease{}, fmt.Errorf("GitHub API 返回 %s：%s", resp.Status, msg)
		}
		return dxvkRelease{}, fmt.Errorf("GitHub API 返回 %s", resp.Status)
	}
	var payload struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
			Digest             string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&payload); err != nil {
		return dxvkRelease{}, fmt.Errorf("解析 GitHub 版本信息失败：%w", err)
	}
	if payload.TagName == "" {
		return dxvkRelease{}, errors.New("GitHub 版本信息缺少 tag_name")
	}
	wanted := "dxvk-" + strings.TrimPrefix(payload.TagName, "v") + ".tar.gz"
	var chosen, fallback *struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
		Digest             string `json:"digest"`
	}
	for i := range payload.Assets {
		asset := &payload.Assets[i]
		if asset.Name == wanted {
			chosen = asset
			break
		}
		if fallback == nil && strings.HasPrefix(asset.Name, "dxvk-") && strings.HasSuffix(asset.Name, ".tar.gz") {
			fallback = asset
		}
	}
	if chosen == nil {
		chosen = fallback
	}
	if chosen == nil || chosen.BrowserDownloadURL == "" {
		return dxvkRelease{}, fmt.Errorf("DXVK %s 发布页中没有 tar.gz 资源", payload.TagName)
	}
	return dxvkRelease{
		Tag:         payload.TagName,
		AssetName:   chosen.Name,
		DownloadURL: chosen.BrowserDownloadURL,
		Digest:      chosen.Digest,
	}, nil
}

func downloadDXVK(ctx context.Context, client *http.Client, url, dest string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "unity-renderer-switcher")
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("下载 DXVK 失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载 DXVK 返回 %s", resp.Status)
	}
	if resp.ContentLength > maxDXVKDownload {
		return "", fmt.Errorf("DXVK 压缩包过大：%d 字节", resp.ContentLength)
	}
	out, err := os.Create(dest)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(out, h), io.LimitReader(resp.Body, maxDXVKDownload+1))
	closeErr := out.Close()
	if copyErr != nil {
		os.Remove(dest)
		return "", copyErr
	}
	if closeErr != nil {
		os.Remove(dest)
		return "", closeErr
	}
	if n > maxDXVKDownload {
		os.Remove(dest)
		return "", fmt.Errorf("DXVK 压缩包超过 %d 字节", maxDXVKDownload)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func verifyDXVKDigest(digest, got string) error {
	digest = strings.TrimSpace(digest)
	if digest == "" {
		return nil
	}
	if !strings.HasPrefix(strings.ToLower(digest), "sha256:") {
		return fmt.Errorf("不支持的摘要格式：%s", digest)
	}
	want := strings.ToLower(strings.TrimSpace(digest[len("sha256:"):]))
	if want != strings.ToLower(got) {
		return fmt.Errorf("DXVK 压缩包 SHA-256 不匹配：期望 %s，实际 %s", want, strings.ToLower(got))
	}
	return nil
}

func dxvkArchForExe(exePath string) string {
	if machine, err := unity.PEMachine(exePath); err == nil && machine == 0x014c {
		return "x32"
	}
	return "x64"
}

func extractDXVK(archivePath, arch, outDir string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("DXVK 压缩包无效：%w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(io.LimitReader(gz, maxDXVKUnpacked+1))
	done := map[string]bool{}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("读取 DXVK 压缩包失败：%w", err)
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			continue
		}
		cleaned := path.Clean(strings.ReplaceAll(hdr.Name, "\\", "/"))
		parts := strings.Split(cleaned, "/")
		if len(parts) < 2 || parts[len(parts)-2] != arch {
			continue
		}
		name := parts[len(parts)-1]
		if name != "d3d11.dll" && name != "dxgi.dll" {
			continue
		}
		if done[name] {
			continue
		}
		if hdr.Size < 0 || hdr.Size > maxDXVKFile {
			return fmt.Errorf("DXVK %s 文件大小异常：%d", name, hdr.Size)
		}
		outPath := filepath.Join(outDir, name)
		out, err := os.Create(outPath)
		if err != nil {
			return err
		}
		n, copyErr := io.Copy(out, io.LimitReader(tr, hdr.Size))
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if n != hdr.Size {
			return fmt.Errorf("DXVK %s 解压不完整", name)
		}
		wantMachine := uint16(0x8664)
		if arch == "x32" {
			wantMachine = 0x014c
		}
		machine, err := unity.PEMachine(outPath)
		if err != nil || machine != wantMachine {
			return fmt.Errorf("DXVK %s 不是有效的 %s PE 文件", name, arch)
		}
		done[name] = true
	}
	if !done["d3d11.dll"] || !done["dxgi.dll"] {
		return fmt.Errorf("DXVK 压缩包中缺少 %s 版 d3d11.dll/dxgi.dll", arch)
	}
	return nil
}

func WriteManifest(dir string, manifest Manifest) error {
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return fsutil.WriteFileReplacing(filepath.Join(dir, ManifestFile), data, 0o644)
}

func ReadManifest(dir string) (Manifest, error) {
	data, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		return Manifest{}, err
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return Manifest{}, err
	}
	if manifest.Files == nil {
		manifest.Files = map[string]string{}
	}
	return manifest, nil
}

func RemoveManifestShortcut(dir string, manifest Manifest) error {
	if !shortcut.SafeShortcutName(manifest.Shortcut) {
		return nil
	}
	err := os.Remove(filepath.Join(manifest.ShortcutDirectory(dir), manifest.Shortcut))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func Cleanup(dir string, targets []DLLHash) error {
	sumsByName := map[string][]string{}
	var names []string
	for _, target := range targets {
		if _, ok := sumsByName[target.Name]; !ok {
			names = append(names, target.Name)
		}
		sumsByName[target.Name] = append(sumsByName[target.Name], target.Sum)
	}
	for _, name := range names {
		path := filepath.Join(dir, name)
		got, err := fsutil.FileSHA256(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		matched := false
		for _, sum := range sumsByName[name] {
			if strings.EqualFold(got, sum) {
				matched = true
				break
			}
		}
		if !matched {
			fmt.Printf("未移除已有 %s（SHA256 不匹配：%s）\n", name, got)
			continue
		}
		if err := os.Remove(path); err != nil {
			return err
		}
		fmt.Printf("已移除 %s (DXVK)\n", name)
	}
	return nil
}

func safeDXVKDLLName(name string) bool {
	return name == "d3d11.dll" || name == "dxgi.dll"
}

func isInstalledDXVK(path, name string, manifest Manifest) bool {
	got, err := fsutil.FileSHA256(path)
	if err != nil {
		return false
	}
	if want := manifest.Files[name]; want != "" && strings.EqualFold(got, want) {
		return true
	}
	for _, target := range DefaultHashes {
		if target.Name == name && strings.EqualFold(got, target.Sum) {
			return true
		}
	}
	return false
}

func installDXVKFiles(gameDir, payloadDir, version, arch string) error {
	payloads := map[string][]byte{}
	for _, name := range []string{"d3d11.dll", "dxgi.dll"} {
		data, err := os.ReadFile(filepath.Join(payloadDir, name))
		if err != nil {
			return fmt.Errorf("缺少 DXVK %s：%w", name, err)
		}
		payloads[name] = data
	}
	existing, _ := ReadManifest(gameDir)
	manifest := Manifest{
		Version:     version,
		Files:       map[string]string{},
		Shortcut:    existing.Shortcut,
		ShortcutDir: existing.ShortcutDir,
		LaunchArgs:  existing.LaunchArgs,
	}
	for _, name := range []string{"d3d11.dll", "dxgi.dll"} {
		cur := filepath.Join(gameDir, name)
		bak := cur + ".unity-renderer.bak"
		if info, err := os.Stat(cur); err == nil && !info.IsDir() {
			if _, err := os.Stat(bak); errors.Is(err, os.ErrNotExist) && !isInstalledDXVK(cur, name, existing) {
				if err := os.Rename(cur, bak); err != nil {
					return fmt.Errorf("备份 %s 失败：%w", name, err)
				}
				fmt.Printf("已备份 %s -> %s\n", name, filepath.Base(bak))
			}
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		data := payloads[name]
		if err := fsutil.WriteFileReplacing(cur, data, 0o644); err != nil {
			return fmt.Errorf("写入 %s 失败：%w", name, err)
		}
		sum := sha256.Sum256(data)
		manifest.Files[name] = hex.EncodeToString(sum[:])
		fmt.Printf("已安装 %s (%s)\n", name, arch)
	}
	return WriteManifest(gameDir, manifest)
}

func installDXVK(ctx context.Context, client *http.Client, apiURL, gameDir, exePath string) error {
	fmt.Println("正在获取 DXVK 最新版本...")
	release, err := fetchLatestDXVK(ctx, client, apiURL)
	if err != nil {
		return err
	}
	fmt.Printf("DXVK %s：%s\n", release.Tag, release.AssetName)
	fmt.Printf("正在下载 %s ...\n", release.DownloadURL)
	tempDir, err := os.MkdirTemp("", "unity-renderer-dxvk-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tempDir)
	archive := filepath.Join(tempDir, "dxvk.tar.gz")
	got, err := downloadDXVK(ctx, client, release.DownloadURL, archive)
	if err != nil {
		return err
	}
	if release.Digest != "" {
		if err := verifyDXVKDigest(release.Digest, got); err != nil {
			return err
		}
		fmt.Println("SHA-256 校验通过。")
	} else {
		fmt.Println("下载完成（发布页未提供摘要）。")
	}
	arch := dxvkArchForExe(exePath)
	payloadDir := filepath.Join(tempDir, "payload")
	if err := os.MkdirAll(payloadDir, 0o755); err != nil {
		return err
	}
	if err := extractDXVK(archive, arch, payloadDir); err != nil {
		return err
	}
	if err := installDXVKFiles(gameDir, payloadDir, release.Tag, arch); err != nil {
		return err
	}
	fmt.Printf("DXVK %s 已安装到 %s。\n", release.Tag, gameDir)
	return nil
}

func RestoreBackups(dir string) error {
	manifest, err := ReadManifest(dir)
	if err == nil {
		names := make([]string, 0, len(manifest.Files))
		for name := range manifest.Files {
			if safeDXVKDLLName(name) {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		for _, name := range names {
			cur := filepath.Join(dir, name)
			got, err := fsutil.FileSHA256(cur)
			if err == nil && strings.EqualFold(got, manifest.Files[name]) {
				if err := os.Remove(cur); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
		}
		if err := RemoveManifestShortcut(dir, manifest); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Remove(filepath.Join(dir, ManifestFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, name := range []string{"d3d11.dll", "dxgi.dll"} {
		bak := filepath.Join(dir, name+".unity-renderer.bak")
		cur := filepath.Join(dir, name)
		if unity.IsFile(bak) {
			if err := os.Remove(cur); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			if err := os.Rename(bak, cur); err != nil {
				return err
			}
			fmt.Printf("Restored %s from this tool's backup.\n", name)
		}
	}
	return nil
}

func CleanupTargets(dir string, base []DLLHash) []DLLHash {
	targets := append([]DLLHash{}, base...)
	manifest, err := ReadManifest(dir)
	if err != nil {
		return targets
	}
	names := make([]string, 0, len(manifest.Files))
	for name := range manifest.Files {
		if safeDXVKDLLName(name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		sum := manifest.Files[name]
		if sum == "" {
			continue
		}
		exists := false
		for _, target := range targets {
			if target.Name == name && strings.EqualFold(target.Sum, sum) {
				exists = true
				break
			}
		}
		if !exists {
			targets = append(targets, DLLHash{Name: name, Sum: sum})
		}
	}
	return targets
}
