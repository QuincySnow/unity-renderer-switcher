package unreal

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// D3D11Arg is the Unreal Engine switch that selects the Direct3D 11 RHI.
const D3D11Arg = "-d3d11"

// GameInfo describes a detected Unreal Engine game.
type GameInfo struct {
	RootDir       string // top-level folder holding Engine\ and <Project>\
	ProjectDir    string // <Root>\<Project>
	Exe           string // real game executable to launch
	InstallDir    string // directory of Exe; where DXVK DLLs belong
	Args          []string
	SupportsD3D11 bool
	SM5Evidence   string // file that proves SM5 (Direct3D 11) shaders were cooked
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// isUnrealRoot reports whether dir is the top of a packaged Unreal build.
func isUnrealRoot(dir string) bool {
	engine := filepath.Join(dir, "Engine")
	if !isDir(engine) {
		return false
	}
	for _, name := range []string{"Binaries", "Config", "Content"} {
		if isDir(filepath.Join(engine, name)) {
			return true
		}
	}
	return false
}

func findRoot(start string) string {
	dir := start
	for i := 0; i < 6; i++ {
		if isUnrealRoot(dir) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return ""
}

func listExes(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var exes []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".exe") {
			continue
		}
		exes = append(exes, entry.Name())
	}
	return exes
}

// chooseExe picks the executable of one project: the exe the caller named,
// an exact <Project>-Win64-Shipping.exe, or the only *Shipping*.exe present.
func chooseExe(win64Dir, project, inputExe string, exes []string) (string, bool) {
	want := strings.ToLower(project + "-Win64-Shipping.exe")
	var exact, shipping string
	shippingCount := 0
	for _, name := range exes {
		full := filepath.Join(win64Dir, name)
		if inputExe != "" && strings.EqualFold(filepath.Clean(full), filepath.Clean(inputExe)) {
			return full, true
		}
		lower := strings.ToLower(name)
		if lower == want {
			exact = full
		}
		if strings.Contains(lower, "shipping") {
			shipping = full
			shippingCount++
		}
	}
	if exact != "" {
		return exact, true
	}
	if shippingCount == 1 {
		return shipping, true
	}
	return "", false
}

type candidate struct {
	projectDir string
	exe        string
}

// projectWithContent returns the first non-engine project folder that carries Content.
func projectWithContent(root string) string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.EqualFold(entry.Name(), "Engine") || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		if isDir(filepath.Join(dir, "Content")) {
			return dir
		}
	}
	return ""
}

const sm5Token = "PCD3D_SM5"

// fileContains reports whether path contains token. maxBytes <= 0 means the whole
// file; tailOnly reads just the last maxBytes (container indexes sit at the end).
func fileContains(path, token string, maxBytes int64, tailOnly bool) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return false
	}
	size := info.Size()
	if maxBytes > 0 {
		if tailOnly {
			if size > maxBytes {
				if _, err := f.Seek(size-maxBytes, io.SeekStart); err != nil {
					return false
				}
				size = maxBytes
			}
		} else if size > maxBytes {
			return false
		}
	}
	data, err := io.ReadAll(io.LimitReader(f, size))
	if err != nil {
		return false
	}
	return bytes.Contains(data, []byte(token))
}

// containerHasSM5 checks packed shader containers: packaged manifests list the
// files inside the pak, IoStore .utoc indexes carry asset names, and legacy
// .pak files keep their index at the end.
func containerHasSM5(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		lower := strings.ToLower(entry.Name())
		switch {
		case strings.HasPrefix(lower, "manifest_") && strings.HasSuffix(lower, ".txt"):
			if fileContains(path, sm5Token, 64<<20, false) {
				return path
			}
		case strings.HasSuffix(lower, ".utoc"):
			if fileContains(path, sm5Token, 128<<20, false) {
				return path
			}
		case strings.HasSuffix(lower, ".pak"):
			if fileContains(path, sm5Token, 8<<20, true) {
				return path
			}
		}
	}
	return ""
}

// d3d11Evidence looks for cooked Direct3D 11 (SM5) shader data, loose or packed.
// Without PCD3D_SM5 shaders the game cannot run the Direct3D 11 RHI, so -d3d11 fails.
func d3d11Evidence(root, projectDir string) string {
	cache := filepath.Join(root, "Engine", "GlobalShaderCache-PCD3D_SM5.bin")
	if isFile(cache) {
		return cache
	}
	dirs := []string{
		filepath.Join(root, "Engine"),
		filepath.Join(root, "Engine", "Content"),
		filepath.Join(projectDir, "Content"),
	}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			if strings.Contains(strings.ToUpper(entry.Name()), sm5Token) {
				return filepath.Join(dir, entry.Name())
			}
		}
	}
	for _, dir := range []string{root, filepath.Join(projectDir, "Content", "Paks")} {
		if found := containerHasSM5(dir); found != "" {
			return found
		}
	}
	return ""
}

// Detect recognizes a packaged Unreal Engine game from a directory or exe path.
// It resolves the real game exe (skipping a root bootstrap launcher when the
// shipping exe exists under <Project>\Binaries\Win64) and checks for SM5 data.
func Detect(path string) (GameInfo, bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return GameInfo{}, false
	}
	info, err := os.Stat(abs)
	if err != nil {
		return GameInfo{}, false
	}
	startDir := abs
	inputExe := ""
	if !info.IsDir() {
		if !strings.EqualFold(filepath.Ext(abs), ".exe") {
			return GameInfo{}, false
		}
		startDir = filepath.Dir(abs)
		inputExe = abs
	}
	root := findRoot(startDir)
	if root == "" {
		return GameInfo{}, false
	}

	var picks []candidate
	entries, err := os.ReadDir(root)
	if err != nil {
		return GameInfo{}, false
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.EqualFold(entry.Name(), "Engine") || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		projectDir := filepath.Join(root, entry.Name())
		win64 := filepath.Join(projectDir, "Binaries", "Win64")
		exes := listExes(win64)
		if exe, ok := chooseExe(win64, entry.Name(), inputExe, exes); ok {
			picks = append(picks, candidate{projectDir: projectDir, exe: exe})
		}
	}

	// Some repacks place the game exe itself next to Engine\ and omit Binaries\Win64.
	if len(picks) == 0 {
		project := projectWithContent(root)
		if project == "" {
			return GameInfo{}, false
		}
		if inputExe != "" && strings.EqualFold(filepath.Dir(inputExe), root) {
			picks = append(picks, candidate{projectDir: project, exe: inputExe})
		} else if inputExe == "" {
			rootExes := listExes(root)
			if len(rootExes) == 1 {
				picks = append(picks, candidate{projectDir: project, exe: filepath.Join(root, rootExes[0])})
			}
		}
	}

	if len(picks) == 0 {
		return GameInfo{}, false
	}
	chosen := picks[0]
	if len(picks) > 1 {
		if inputExe == "" {
			return GameInfo{}, false
		}
		matched := false
		for _, pick := range picks {
			if strings.EqualFold(filepath.Clean(pick.exe), filepath.Clean(inputExe)) {
				chosen = pick
				matched = true
				break
			}
		}
		if !matched {
			return GameInfo{}, false
		}
	}

	evidence := d3d11Evidence(root, chosen.projectDir)
	game := GameInfo{
		RootDir:       root,
		ProjectDir:    chosen.projectDir,
		Exe:           chosen.exe,
		InstallDir:    filepath.Dir(chosen.exe),
		SupportsD3D11: evidence != "",
		SM5Evidence:   evidence,
	}
	if game.SupportsD3D11 {
		game.Args = []string{D3D11Arg}
	}
	return game, true
}
