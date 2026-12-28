package dxvk

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"unity-renderer-switcher/internal/testutil"
)

func makeDXVKArchive(t *testing.T, entries map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, data := range entries {
		hdr := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(data))}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestInstallDXVKFromRelease(t *testing.T) {
	gameDir := t.TempDir()
	exe := testutil.MakeUnityGame(t, gameDir, "Demo")
	if err := os.WriteFile(filepath.Join(gameDir, "d3d11.dll"), []byte("original-d3d11"), 0o644); err != nil {
		t.Fatal(err)
	}
	d3d11 := testutil.PeStub(0x8664)
	dxgi := testutil.PeStub(0x8664)
	archive := makeDXVKArchive(t, map[string][]byte{
		"dxvk-9.9.9/x64/d3d11.dll": d3d11,
		"dxvk-9.9.9/x64/dxgi.dll":  dxgi,
		"dxvk-9.9.9/x32/d3d11.dll": []byte("wrong-arch"),
	})
	sum := sha256.Sum256(archive)
	digest := "sha256:" + hex.EncodeToString(sum[:])

	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v9.9.9",
				"assets": []map[string]any{{
					"name":                 "dxvk-9.9.9.tar.gz",
					"browser_download_url": server.URL + "/download/dxvk-9.9.9.tar.gz",
					"digest":               digest,
				}},
			})
		case "/download/dxvk-9.9.9.tar.gz":
			_, _ = w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	if err := installDXVK(context.Background(), server.Client(), server.URL+"/latest", gameDir, exe); err != nil {
		t.Fatalf("installDXVK: %v", err)
	}
	gotD3D11, err := os.ReadFile(filepath.Join(gameDir, "d3d11.dll"))
	if err != nil || !bytes.Equal(gotD3D11, d3d11) {
		t.Fatalf("installed d3d11.dll mismatch: %v", err)
	}
	gotDXGI, err := os.ReadFile(filepath.Join(gameDir, "dxgi.dll"))
	if err != nil || !bytes.Equal(gotDXGI, dxgi) {
		t.Fatalf("installed dxgi.dll mismatch: %v", err)
	}
	bak, err := os.ReadFile(filepath.Join(gameDir, "d3d11.dll.unity-renderer.bak"))
	if err != nil || string(bak) != "original-d3d11" {
		t.Fatalf("backup = %q, err=%v", bak, err)
	}
	if _, err := os.Stat(filepath.Join(gameDir, "dxgi.dll.unity-renderer.bak")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected dxgi backup: %v", err)
	}
	if _, err := ReadManifest(gameDir); err != nil {
		t.Fatalf("manifest not written: %v", err)
	}

	if err := RestoreBackups(gameDir); err != nil {
		t.Fatalf("RestoreBackups: %v", err)
	}
	restored, err := os.ReadFile(filepath.Join(gameDir, "d3d11.dll"))
	if err != nil || string(restored) != "original-d3d11" {
		t.Fatalf("restored d3d11 = %q, err=%v", restored, err)
	}
	if _, err := os.Stat(filepath.Join(gameDir, "dxgi.dll")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("installed dxgi.dll was not removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(gameDir, ManifestFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("manifest still exists: %v", err)
	}
}

func TestInstallDXVKRejectsBadDigest(t *testing.T) {
	gameDir := t.TempDir()
	exe := testutil.MakeUnityGame(t, gameDir, "Demo")
	if err := os.WriteFile(filepath.Join(gameDir, "d3d11.dll"), []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	archive := makeDXVKArchive(t, map[string][]byte{
		"dxvk-9.9.9/x64/d3d11.dll": testutil.PeStub(0x8664),
		"dxvk-9.9.9/x64/dxgi.dll":  testutil.PeStub(0x8664),
	})
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/latest" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v9.9.9",
				"assets": []map[string]any{{
					"name":                 "dxvk-9.9.9.tar.gz",
					"browser_download_url": server.URL + "/download/dxvk-9.9.9.tar.gz",
					"digest":               "sha256:0000",
				}},
			})
			return
		}
		_, _ = w.Write(archive)
	}))
	defer server.Close()

	if err := installDXVK(context.Background(), server.Client(), server.URL+"/latest", gameDir, exe); err == nil {
		t.Fatal("expected digest error")
	}
	got, err := os.ReadFile(filepath.Join(gameDir, "d3d11.dll"))
	if err != nil || string(got) != "original" {
		t.Fatalf("original DLL changed: %q, err=%v", got, err)
	}
	if _, err := os.Stat(filepath.Join(gameDir, "dxgi.dll")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dxgi.dll should not be installed: %v", err)
	}
}

func TestExtractDXVKSelectsArch(t *testing.T) {
	dir := t.TempDir()
	x64 := testutil.PeStub(0x8664)
	x32 := testutil.PeStub(0x014c)
	archive := makeDXVKArchive(t, map[string][]byte{
		"dxvk-9.9.9/x64/d3d11.dll": x64,
		"dxvk-9.9.9/x64/dxgi.dll":  x64,
		"dxvk-9.9.9/x32/d3d11.dll": x32,
		"dxvk-9.9.9/x32/dxgi.dll":  x32,
	})
	archivePath := filepath.Join(dir, "dxvk.tar.gz")
	if err := os.WriteFile(archivePath, archive, 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := extractDXVK(archivePath, "x32", outDir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"d3d11.dll", "dxgi.dll"} {
		got, err := os.ReadFile(filepath.Join(outDir, name))
		if err != nil || !bytes.Equal(got, x32) {
			t.Fatalf("%s = %v, err=%v", name, got, err)
		}
	}
}

func TestDXVKCleanupTargetsIncludeManifest(t *testing.T) {
	dir := t.TempDir()
	if err := WriteManifest(dir, Manifest{
		Version: "v9.9.9",
		Files:   map[string]string{"d3d11.dll": "abc"},
	}); err != nil {
		t.Fatal(err)
	}
	targets := CleanupTargets(dir, DefaultHashes)
	found := false
	for _, target := range targets {
		if target.Name == "d3d11.dll" && target.Sum == "abc" {
			found = true
		}
	}
	if !found {
		t.Fatalf("manifest hash missing from targets: %#v", targets)
	}
}

func TestRestoreCorruptManifestFails(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "d3d11.dll"), []byte("installed-dll"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ManifestFile), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RestoreBackups(dir); err == nil {
		t.Fatal("expected corrupt manifest error")
	}
	if _, err := os.Stat(filepath.Join(dir, ManifestFile)); err != nil {
		t.Fatalf("manifest should be kept: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "d3d11.dll")); err != nil {
		t.Fatalf("DLL should be kept: %v", err)
	}
}

func TestInstallDXVKDoesNotBackupExistingDXVK(t *testing.T) {
	gameDir := t.TempDir()
	oldD3D11 := testutil.PeStub(0x8664)
	oldDXGI := testutil.PeStub(0x8664)
	if err := os.WriteFile(filepath.Join(gameDir, "d3d11.dll"), oldD3D11, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gameDir, "dxgi.dll"), oldDXGI, 0o644); err != nil {
		t.Fatal(err)
	}
	sumOld11 := sha256.Sum256(oldD3D11)
	sumOldDXGI := sha256.Sum256(oldDXGI)
	if err := WriteManifest(gameDir, Manifest{
		Version: "v1.0.0",
		Files: map[string]string{
			"d3d11.dll": hex.EncodeToString(sumOld11[:]),
			"dxgi.dll":  hex.EncodeToString(sumOldDXGI[:]),
		},
	}); err != nil {
		t.Fatal(err)
	}
	payloadDir := t.TempDir()
	newD3D11 := append(testutil.PeStub(0x8664), 1)
	newDXGI := append(testutil.PeStub(0x8664), 2)
	if err := os.WriteFile(filepath.Join(payloadDir, "d3d11.dll"), newD3D11, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(payloadDir, "dxgi.dll"), newDXGI, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := installDXVKFiles(gameDir, payloadDir, "v9.9.9", "x64"); err != nil {
		t.Fatal(err)
	}
	if err := installDXVKFiles(gameDir, payloadDir, "v9.9.9", "x64"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"d3d11.dll", "dxgi.dll"} {
		if _, err := os.Stat(filepath.Join(gameDir, name+".unity-renderer.bak")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("existing DXVK was backed up as original: %s", name)
		}
	}
}

func TestCleanupDXVKOnlyRemovesMatchingHash(t *testing.T) {
	dir := t.TempDir()
	payload := []byte("matching dll")
	sum := sha256.Sum256(payload)
	targets := []DLLHash{
		{Name: "d3d11.dll", Sum: hex.EncodeToString(sum[:])},
		{Name: "dxgi.dll", Sum: "0000"},
	}
	if err := os.WriteFile(filepath.Join(dir, "d3d11.dll"), payload, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dxgi.dll"), []byte("different"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Cleanup(dir, targets); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "d3d11.dll")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("matching DLL still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "dxgi.dll")); err != nil {
		t.Fatalf("mismatched DLL was removed: %v", err)
	}
}
