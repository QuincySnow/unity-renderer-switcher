package bottles

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"unity-renderer-switcher/internal/cli"
	"unity-renderer-switcher/internal/fsutil"
	"unity-renderer-switcher/internal/unity"
)

const flagD3D11 = "-force-d3d11"

type bottlesOptions struct {
	game    string
	action  string // "add", "restore", "check"
	bottle  string
	program string
	dataDir string
}

type bottle struct {
	name string
	file string
	wine string
	doc  *yaml.Node
	root *yaml.Node
	ext  *yaml.Node
}

type programHit struct {
	key  string
	node *yaml.Node
}

func Run(args []string) int {
	if len(args) == 0 {
		return runBottlesInteractive()
	}
	opts, help, err := parseBottlesArgs(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if help {
		fmt.Print(bottlesUsage)
		return 0
	}
	return runBottlesAction(opts)
}

func runBottlesInteractive() int {
	reader := bufio.NewReader(os.Stdin)
	fmt.Println("Unity Renderer Switcher · Linux / Bottles")
	fmt.Println("1. 设置 D3D11 启动参数（保留 DXVK）")
	fmt.Println("2. 查看当前启动参数")
	fmt.Println("3. 恢复原启动参数")
	fmt.Println("4. 退出")
	var action string
	for {
		choice := strings.TrimSpace(cli.Prompt(reader, "选择 1-4 [默认 1]: "))
		if choice == "" {
			choice = "1"
		}
		switch choice {
		case "1":
			action = "add"
		case "2":
			action = "check"
		case "3":
			action = "restore"
		case "4":
			return 0
		default:
			fmt.Println("请输入 1、2、3 或 4。")
			continue
		}
		break
	}
	game, ok := cli.AskInteractiveGame(reader)
	if !ok {
		return 3
	}
	return runBottlesAction(bottlesOptions{
		game:   game,
		action: action,
		bottle: cli.AskBottleName(reader),
	})
}

func parseBottlesArgs(args []string) (bottlesOptions, bool, error) {
	var opts bottlesOptions
	setAction := func(action string) error {
		if opts.action != "" && opts.action != action {
			return errors.New("用法错误：--direct3d11/--dxvk、--restore、--check 只能选一个。")
		}
		opts.action = action
		return nil
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, value, hasValue := arg, "", false
		if idx := strings.Index(arg, "="); idx >= 0 && strings.HasPrefix(arg, "-") {
			name, value, hasValue = arg[:idx], arg[idx+1:], true
		}
		takeValue := func() (string, error) {
			if hasValue {
				if value == "" {
					return "", fmt.Errorf("用法错误：%s 需要一个参数。", name)
				}
				return value, nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("用法错误：%s 需要一个参数。", name)
			}
			i++
			return args[i], nil
		}
		switch name {
		case "--direct3d11", "--dxvk":
			if err := setAction("add"); err != nil {
				return opts, false, err
			}
		case "--restore":
			if err := setAction("restore"); err != nil {
				return opts, false, err
			}
		case "--check":
			if err := setAction("check"); err != nil {
				return opts, false, err
			}
		case "--bottle":
			v, err := takeValue()
			if err != nil {
				return opts, false, err
			}
			opts.bottle = v
		case "--program":
			v, err := takeValue()
			if err != nil {
				return opts, false, err
			}
			opts.program = v
		case "--data-dir":
			v, err := takeValue()
			if err != nil {
				return opts, false, err
			}
			opts.dataDir = v
		case "-h", "--help":
			return opts, true, nil
		default:
			if strings.HasPrefix(arg, "-") {
				return opts, false, fmt.Errorf("用法错误：未知参数 %s", arg)
			}
			if opts.game != "" {
				return opts, false, fmt.Errorf("用法错误：多余的参数 %s", arg)
			}
			opts.game = arg
		}
	}
	if opts.action == "" {
		// Kept from the original CLI: no action flag applies the D3D11 argument.
		opts.action = "add"
	}
	return opts, false, nil
}

func SetLaunch(game, bottle string) int {
	return runBottlesAction(bottlesOptions{game: game, action: "add", bottle: bottle})
}

func Check(game, bottle string) int {
	return runBottlesAction(bottlesOptions{game: game, action: "check", bottle: bottle})
}

func Restore(game, bottle string) int {
	return runBottlesAction(bottlesOptions{game: game, action: "restore", bottle: bottle})
}

func runBottlesAction(opts bottlesOptions) int {
	if opts.game == "" {
		fmt.Fprintln(os.Stderr, "用法：unity-renderer-switcher <游戏目录或exe> [--direct3d11|--dxvk|--restore|--check] [--bottle 名称] [--program 程序名] [--data-dir 目录]")
		return 2
	}
	spec := expandUser(opts.game)
	info, err := os.Stat(spec)
	if err != nil {
		fmt.Fprintln(os.Stderr, "路径不存在："+spec)
		return 3
	}
	var exe, root string
	if info.IsDir() {
		root = unity.ResolvePath(spec)
		entries, err := os.ReadDir(root)
		if err != nil {
			fmt.Fprintln(os.Stderr, "无法读取目录："+root)
			return 3
		}
		var candidates []string
		for _, entry := range entries {
			if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".exe") {
				continue
			}
			base := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
			if strings.Contains(strings.ToLower(entry.Name()), "unitycrashhandler") {
				continue
			}
			if unity.HasUnityLayout(root, base) {
				candidates = append(candidates, entry.Name())
			}
		}
		sort.Strings(candidates)
		if len(candidates) != 1 {
			fmt.Fprintf(os.Stderr, "找到 %d 个 Unity 候选；请指定正确 exe。\n", len(candidates))
			return 3
		}
		exe = filepath.Join(root, candidates[0])
	} else {
		if !strings.EqualFold(filepath.Ext(spec), ".exe") {
			fmt.Fprintln(os.Stderr, "请给 Windows Unity .exe 或目录。原生 Linux Unity 不用 D3D11。")
			return 3
		}
		exe = unity.ResolvePath(spec)
		root = filepath.Dir(exe)
	}
	if err := unity.CheckWindowsPE(exe); err != nil {
		if errors.Is(err, unity.ErrNotX86) {
			fmt.Fprintln(os.Stderr, "不是 x86/x64 Windows PE，未修改。")
		} else {
			fmt.Fprintln(os.Stderr, "不是 Windows PE；原生 Linux 的 Unity 不存在该系统 D3D11 路径。")
		}
		return 3
	}
	fmt.Println("Unity:", exe)

	bottles := listBottles(opts.dataDir)
	var chosenBottles []*bottle
	for _, b := range bottles {
		if opts.bottle == "" || b.name == opts.bottle {
			chosenBottles = append(chosenBottles, b)
		}
	}
	if len(chosenBottles) == 0 {
		fmt.Fprintln(os.Stderr, "没有读到 Bottles 的 bottle.yml（或 --bottle 名称不对）。Flatpak 在 ~/.var/app/com.usebottles.bottles/data/bottles/bottles/，用 --data-dir 指定实际数据目录。未修改。")
		return 5
	}

	type row struct {
		b   *bottle
		key string
		p   *yaml.Node
	}
	var rows []row
	for _, b := range chosenBottles {
		for _, hit := range candidatePrograms(b, exe) {
			if opts.program != "" {
				pname := scalarString(mapGet(hit.node, "name"))
				pid := scalarString(mapGet(hit.node, "id"))
				if opts.program != hit.key && opts.program != pname && opts.program != pid {
					continue
				}
			}
			rows = append(rows, row{b: b, key: hit.key, p: hit.node})
		}
	}
	if len(rows) == 0 {
		fmt.Fprintln(os.Stderr, "没在所选 Bottle 的 Programs 找到这个 exe 的路径。先在 Bottles 添加/运行该游戏，或用 --bottle 指定、--program 明确程序项。未修改。")
		return 5
	}
	if len(rows) != 1 {
		fmt.Fprintln(os.Stderr, "找到多个匹配项：")
		for _, r := range rows {
			fmt.Fprintf(os.Stderr, "  %s / %s %s %s\n", r.b.name, r.key, scalarString(mapGet(r.p, "name")), scalarString(mapGet(r.p, "path")))
		}
		fmt.Fprintln(os.Stderr, "请用 --bottle 或 --program 唯一确定一个程序项；未修改。")
		return 5
	}

	b, ident, p := rows[0].b, rows[0].key, rows[0].p
	fmt.Printf("Bottle: %s | Program: %s | %s\n", b.name, scalarString(mapGet(p, "name")), ident)
	fmt.Println("配置:", b.file)

	journal := journalPath(b.file)
	saved, err := readJournal(journal)
	if err != nil {
		fmt.Fprintln(os.Stderr, "读取记录失败："+err.Error())
		return 5
	}
	old, hasOld := saved[ident]

	if opts.action == "check" {
		fmt.Printf("args_enabled=%s args=%s dxvk=%s vkd3d=%s\n",
			displayNode(mapGet(p, "arguments_enabled"), "(Bottles 默认启用)"),
			displayNode(mapGet(p, "arguments"), "None"),
			displayNode(mapGet(p, "dxvk"), "(Bottle 默认)"),
			displayNode(mapGet(p, "vkd3d"), "(Bottle 默认)"))
		return 0
	}

	if opts.action == "restore" {
		if !hasOld {
			fmt.Fprintln(os.Stderr, "对此程序项没有记录过本工具的修改。")
			return 5
		}
		for _, k := range []string{"arguments", "arguments_enabled", "dxvk", "vkd3d", "arguments_original"} {
			if v, ok := old[k]; ok {
				mapSet(p, k, anyToNode(v))
			} else {
				mapDelete(p, k)
			}
		}
		delete(saved, ident)
	} else {
		if !hasOld {
			entry := map[string]any{}
			for _, k := range []string{"arguments", "arguments_enabled", "dxvk", "vkd3d"} {
				if n := mapGet(p, k); n != nil {
					var v any
					if err := n.Decode(&v); err == nil {
						entry[k] = v
					}
				}
			}
			saved[ident] = entry
		}
		// New parameter -force-d3d11. Don't override dxvk or global DXVK or VKD3D.
		mapSet(p, "arguments_enabled", boolNode(true))
		mapSet(p, "arguments", strNode(forceSet(argText(mapGet(p, "arguments")))))
	}

	if opts.action == "restore" {
		if err := writeYAMLAtomic(b.file, b.doc); err != nil {
			fmt.Fprintln(os.Stderr, "写入配置失败："+err.Error())
			return 5
		}
		if err := writeJournal(journal, saved); err != nil {
			fmt.Fprintln(os.Stderr, "写入记录失败："+err.Error())
			return 5
		}
	} else {
		if err := writeJournal(journal, saved); err != nil {
			fmt.Fprintln(os.Stderr, "写入记录失败："+err.Error())
			return 5
		}
		if err := writeYAMLAtomic(b.file, b.doc); err != nil {
			fmt.Fprintln(os.Stderr, "写入配置失败："+err.Error())
			return 5
		}
	}
	fmt.Println("已更新此程序的启动参数（DXVK 设置未改）。退出并重启 Bottles；从 Programs 中这个游戏启动。")
	fmt.Printf("若改错了：unity-renderer-switcher %s --restore --bottle %s\n", shellQuote(root), shellQuote(b.name))
	return 0
}

var windowsDrivePath = regexp.MustCompile(`^[A-Za-z]:[\\/]`)

func expandUser(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home := os.Getenv("HOME")
		if home == "" {
			home, _ = os.UserHomeDir()
		}
		if p == "~" {
			return home
		}
		return filepath.Join(home, p[2:])
	}
	return p
}

func dataRoots() []string {
	home := os.Getenv("HOME")
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	var roots []string
	seen := map[string]bool{}
	add := func(p string) {
		if p != "" && !seen[p] {
			seen[p] = true
			roots = append(roots, p)
		}
	}
	if v := os.Getenv("BOTTLES_DATA_DIR"); v != "" {
		add(expandUser(v))
	}
	flatpak := filepath.Join(home, ".var", "app", "com.usebottles.bottles")
	if os.Getenv("FLATPAK_ID") != "" || unity.IsDir(flatpak) {
		add(filepath.Join(flatpak, "data", "bottles"))
	}
	add(filepath.Join(home, ".local", "share", "bottles"))
	add(filepath.Join(home, ".bottles"))
	return roots
}

func listBottles(dataDir string) []*bottle {
	roots := dataRoots()
	if dataDir != "" {
		roots = []string{expandUser(dataDir)}
	}
	var result []*bottle
	seen := map[string]bool{}
	for _, d := range roots {
		if !unity.IsDir(d) {
			continue
		}
		var paths []string
		for _, pattern := range []string{
			filepath.Join(d, "bottles", "*", "bottle.yml"),
			filepath.Join(d, "*", "bottle.yml"),
		} {
			matches, _ := filepath.Glob(pattern)
			paths = append(paths, matches...)
		}
		sort.Strings(paths)
		for _, f := range paths {
			if seen[f] {
				continue
			}
			seen[f] = true
			b, err := loadBottle(f, d)
			if err != nil {
				continue
			}
			result = append(result, b)
		}
	}
	return result
}

func loadBottle(file, dataRoot string) (*bottle, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	root := &doc
	if doc.Kind == yaml.DocumentNode {
		if len(doc.Content) == 0 {
			return nil, errors.New("empty YAML")
		}
		root = doc.Content[0]
	}
	if root.Kind != yaml.MappingNode {
		return nil, errors.New("YAML root is not a mapping")
	}
	ext := mapGet(root, "External_Programs")
	if ext == nil || ext.Kind != yaml.MappingNode {
		return nil, errors.New("no External_Programs mapping")
	}
	name := scalarString(mapGet(root, "Name"))
	if name == "" {
		name = filepath.Base(filepath.Dir(file))
	}
	wd := filepath.Dir(file)
	stored := scalarString(mapGet(root, "Path"))
	if stored != "" && !windowsDrivePath.MatchString(stored) {
		wp := expandUser(stored)
		if filepath.IsAbs(wp) {
			if unity.IsDir(filepath.Join(wp, "drive_c")) {
				wd = wp
			}
		} else {
			for _, base := range []string{filepath.Join(dataRoot, "bottles"), dataRoot} {
				alt := filepath.Join(base, wp)
				if unity.IsDir(filepath.Join(alt, "drive_c")) {
					wd = alt
					break
				}
			}
		}
	}
	return &bottle{name: name, file: file, wine: wd, doc: &doc, root: root, ext: ext}, nil
}

func candidatePrograms(b *bottle, target string) []programHit {
	var hits []programHit
	for i := 0; i+1 < len(b.ext.Content); i += 2 {
		key := b.ext.Content[i].Value
		p := b.ext.Content[i+1]
		if p.Kind != yaml.MappingNode {
			continue
		}
		if sameWinFile(scalarString(mapGet(p, "path")), target, b.wine) {
			hits = append(hits, programHit{key: key, node: p})
		}
	}
	return hits
}

func normPath(s string) string {
	s = strings.ReplaceAll(s, "\\", "/")
	s = strings.TrimRight(s, "/")
	return strings.ToLower(s)
}

// sameWinFile matches an explicit Wine path, including its drive letter; no filename-only guess.
func sameWinFile(got, wanted, wine string) bool {
	g := normPath(got)
	w := normPath(wanted)
	if g == w {
		return true
	}
	wantedAbs := unity.ResolvePath(wanted)
	driveC := unity.ResolvePath(filepath.Join(wine, "drive_c"))
	rel, err := filepath.Rel(driveC, wantedAbs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return false
	}
	return g == "c:/"+strings.ToLower(filepath.ToSlash(rel))
}

func forceSet(text string) string {
	for _, arg := range shellSplit(text) {
		if arg == flagD3D11 {
			return text
		}
	}
	if strings.TrimSpace(text) == "" {
		return flagD3D11
	}
	return text + " " + flagD3D11
}

func shellSplit(s string) []string {
	var args []string
	var buf strings.Builder
	inArg := false
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
				continue
			}
			if quote == '"' && c == '\\' && i+1 < len(s) {
				i++
				buf.WriteByte(s[i])
				continue
			}
			buf.WriteByte(c)
			inArg = true
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
			inArg = true
		case '\\':
			if i+1 < len(s) {
				i++
				buf.WriteByte(s[i])
			} else {
				buf.WriteByte(c)
			}
			inArg = true
		case ' ', '\t', '\n', '\r':
			if inArg {
				args = append(args, buf.String())
				buf.Reset()
				inArg = false
			}
		default:
			buf.WriteByte(c)
			inArg = true
		}
	}
	if inArg {
		args = append(args, buf.String())
	}
	return args
}

func shellQuote(s string) string {
	if s != "" {
		safe := true
		for _, r := range s {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("_@%+=:,./-", r)) {
				safe = false
				break
			}
		}
		if safe {
			return s
		}
	}
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

func journalPath(configFile string) string {
	sum := sha256.Sum256([]byte(configFile))
	h := hex.EncodeToString(sum[:])[:16]
	return filepath.Join(filepath.Dir(configFile), filepath.Base(configFile)+".unity-renderer-"+h+".json")
}

func readJournal(path string) (map[string]map[string]any, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]map[string]any{}, nil
	}
	if err != nil {
		return nil, err
	}
	var saved map[string]map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&saved); err != nil {
		return nil, err
	}
	if saved == nil {
		saved = map[string]map[string]any{}
	}
	return saved, nil
}

func writeJournal(path string, saved map[string]map[string]any) error {
	if len(saved) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(saved); err != nil {
		return err
	}
	data := bytes.TrimRight(buf.Bytes(), "\n")
	return fsutil.WriteFileReplacing(path, data, 0o644)
}

func writeYAMLAtomic(file string, doc *yaml.Node) error {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return err
	}
	if err := enc.Close(); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if info, err := os.Stat(file); err == nil {
		mode = info.Mode().Perm()
	}
	tmp := file + ".unity-renderer.tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), mode); err != nil {
		return err
	}
	if err := os.Rename(tmp, file); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func mapGet(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func mapSet(m *yaml.Node, key string, value *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = value
			return
		}
	}
	m.Content = append(m.Content, strNode(key), value)
}

func mapDelete(m *yaml.Node, key string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content = append(m.Content[:i], m.Content[i+2:]...)
			return
		}
	}
}

func scalarString(n *yaml.Node) string {
	if n == nil || n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
		return ""
	}
	return n.Value
}

func argText(n *yaml.Node) string {
	if n == nil || n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
		return ""
	}
	if n.Tag == "!!bool" && strings.EqualFold(n.Value, "false") {
		return ""
	}
	return n.Value
}

func displayNode(n *yaml.Node, fallback string) string {
	if n == nil {
		return fallback
	}
	if n.Kind != yaml.ScalarNode {
		return n.Value
	}
	switch n.Tag {
	case "!!null":
		return "None"
	case "!!bool":
		if n.Value == "true" || n.Value == "True" {
			return "True"
		}
		return "False"
	default:
		return n.Value
	}
}

func strNode(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}
}

func boolNode(b bool) *yaml.Node {
	v := "false"
	if b {
		v = "true"
	}
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: v}
}

func anyToNode(v any) *yaml.Node {
	switch x := v.(type) {
	case nil:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
	case bool:
		return boolNode(x)
	case string:
		return strNode(x)
	case json.Number:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: x.String()}
	default:
		var n yaml.Node
		data, err := yaml.Marshal(x)
		if err == nil && yaml.Unmarshal(data, &n) == nil && len(n.Content) > 0 {
			if n.Kind == yaml.DocumentNode {
				return n.Content[0]
			}
			return &n
		}
		return strNode(fmt.Sprint(x))
	}
}

const bottlesUsage = `用法：
  unity-renderer-switcher                         （无参数进入 1/2/3/4 交互菜单）
  unity-renderer-switcher <游戏目录或exe> [--direct3d11|--dxvk] [--bottle 名称] [--program 程序名] [--data-dir 目录]
  unity-renderer-switcher <游戏目录或exe> --check [--bottle 名称] [--program 程序名] [--data-dir 目录]
  unity-renderer-switcher <游戏目录或exe> --restore [--bottle 名称] [--program 程序名] [--data-dir 目录]
  unity-renderer-switcher windows [1|2|3|4] [游戏目录或exe]
  unity-renderer-switcher windows --game 路径 --action Check|Dx11|Dxvk|DxvkLog|Restore|Launch|InstallDxvk|SetLaunch [--log-path 路径] [--seconds N]
`
