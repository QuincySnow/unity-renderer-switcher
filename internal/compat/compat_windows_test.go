//go:build windows

package compat

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFullscreenTokenRoundTrip(t *testing.T) {
	cases := []struct {
		in      string
		added   string
		changed bool
	}{
		{"", "~ " + disableFullscreenToken, true},
		{"~ HIGHDPIAWARE", "~ HIGHDPIAWARE " + disableFullscreenToken, true},
		{"~ " + disableFullscreenToken, "~ " + disableFullscreenToken, false},
	}
	for _, tc := range cases {
		got, changed := addFullscreenToken(tc.in)
		if got != tc.added || changed != tc.changed {
			t.Fatalf("addFullscreenToken(%q) = %q, %v; want %q, %v", tc.in, got, changed, tc.added, tc.changed)
		}
	}
	if !hasFullscreenToken("~ HIGHDPIAWARE " + disableFullscreenToken) {
		t.Fatal("hasFullscreenToken missed token")
	}
	if hasFullscreenToken("~ HIGHDPIAWARE") {
		t.Fatal("hasFullscreenToken false positive")
	}
	if got, removed := removeFullscreenToken("~ " + disableFullscreenToken); removed != true || got != "" {
		t.Fatalf("remove only token = %q, %v", got, removed)
	}
	if got, removed := removeFullscreenToken("~ HIGHDPIAWARE " + disableFullscreenToken); removed != true || got != "~ HIGHDPIAWARE" {
		t.Fatalf("remove preserving flag = %q, %v", got, removed)
	}
}

func TestDisableFullscreenOptimizationsRegistry(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "Game.exe")
	t.Cleanup(func() { _, _ = RemoveDisableFullscreenOptimizations(exe) })

	key, err := openLayersKey(true, true)
	if err != nil {
		t.Fatal(err)
	}
	defer procRegCloseKey.Call(key)
	if err := setLayerValue(key, exe, "~ HIGHDPIAWARE"); err != nil {
		t.Fatal(err)
	}

	added, err := DisableFullscreenOptimizations(exe)
	if err != nil || !added {
		t.Fatalf("DisableFullscreenOptimizations = %v, %v", added, err)
	}
	value, err := queryLayerValue(key, exe)
	if err != nil {
		t.Fatal(err)
	}
	if want := "~ HIGHDPIAWARE " + disableFullscreenToken; value != want {
		t.Fatalf("registry value = %q, want %q", value, want)
	}
	if added, err := DisableFullscreenOptimizations(exe); err != nil || added {
		t.Fatalf("second DisableFullscreenOptimizations = %v, %v", added, err)
	}
	has, err := HasDisableFullscreenOptimizations(exe)
	if err != nil || !has {
		t.Fatalf("HasDisableFullscreenOptimizations = %v, %v", has, err)
	}

	removed, err := RemoveDisableFullscreenOptimizations(exe)
	if err != nil || !removed {
		t.Fatalf("RemoveDisableFullscreenOptimizations = %v, %v", removed, err)
	}
	value, err = queryLayerValue(key, exe)
	if err != nil {
		t.Fatal(err)
	}
	if value != "~ HIGHDPIAWARE" {
		t.Fatalf("registry value after remove = %q", value)
	}
	if removed, err := RemoveDisableFullscreenOptimizations(exe); err != nil || removed {
		t.Fatalf("second RemoveDisableFullscreenOptimizations = %v, %v", removed, err)
	}

	// Removing the only token should remove the whole registry value.
	if err := deleteLayerValue(key, exe); err != nil {
		t.Fatal(err)
	}
	if added, err := DisableFullscreenOptimizations(exe); err != nil || !added {
		t.Fatalf("Disable on empty value = %v, %v", added, err)
	}
	if removed, err := RemoveDisableFullscreenOptimizations(exe); err != nil || !removed {
		t.Fatalf("Remove only token = %v, %v", removed, err)
	}
	if _, err := queryLayerValue(key, exe); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("registry value should be deleted, err=%v", err)
	}
}
