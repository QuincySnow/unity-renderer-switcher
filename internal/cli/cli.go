package cli

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// Prompt prints text and reads one trimmed line from reader.
func Prompt(reader *bufio.Reader, text string) string {
	fmt.Print(text)
	line, err := reader.ReadString('\n')
	if err != nil && line == "" {
		return ""
	}
	return strings.TrimRight(line, "\r\n")
}

func AskInteractiveGame(reader *bufio.Reader) (string, bool) {
	game := strings.TrimSpace(Prompt(reader, "输入游戏目录或 exe 路径: "))
	if game == "" {
		fmt.Fprintln(os.Stderr, "未输入游戏路径，未修改。")
		return "", false
	}
	return strings.Trim(game, `"'`), true
}

func AskBottleName(reader *bufio.Reader) string {
	return strings.TrimSpace(Prompt(reader, "Bottle 名称（留空自动查找）: "))
}
