//go:build !windows

package compat

// DisableFullscreenOptimizations is only implemented on Windows.
func DisableFullscreenOptimizations(string) (bool, error) { return false, nil }

func RemoveDisableFullscreenOptimizations(string) (bool, error) { return false, nil }

func HasDisableFullscreenOptimizations(string) (bool, error) { return false, nil }
