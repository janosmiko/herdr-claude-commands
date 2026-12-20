package main

import (
	"encoding/base64"
	"fmt"
	"strings"
)

// hints are the keys that copy a command, home row first. They also cap the list.
const hints = "asdfghjklqwertyuiopzxcvbnm"

// previewLines caps the lines shown for one multiline command.
const previewLines = 4

const (
	header    = "Key: copy. Shift+key: copy without \"! \". Enter: newest. Esc: close."
	hintStyle = "\x1b[1;33m"
	dimStyle  = "\x1b[2m"
	reset     = "\x1b[0m"
)

// render returns the picker rows and how many commands they show. Only whole
// commands that fit the popup are shown, so no hint key copies a hidden command.
// ponytail: widths count runes, so wide CJK text can overflow a row.
func render(cmds []string, width, height int) ([]string, int) {
	rows := []string{header, ""}
	for i, cmd := range cmds {
		block := commandRows(i, cmd, width)
		reserve := 0
		if i < len(cmds)-1 {
			reserve = 1
		}
		if len(rows)+len(block)+reserve > height {
			rest := len(cmds) - i
			verb := "do not fit"
			if rest == 1 {
				verb = "does not fit"
			}
			rows = append(rows, fmt.Sprintf("%s   … %s %s%s", dimStyle, plural(rest, "more command"), verb, reset))
			return rows[:min(height, len(rows))], i
		}
		rows = append(rows, block...)
	}
	return rows, len(cmds)
}

func commandRows(i int, cmd string, width int) []string {
	// Answers come from a model, so control characters must not reach the terminal.
	cmd = strings.Map(func(r rune) rune {
		if r == '\t' {
			return ' '
		}
		if (r < 0x20 && r != '\n') || (r >= 0x7f && r < 0xa0) {
			return -1
		}
		return r
	}, cmd)
	lines := strings.Split(cmd, "\n")
	var rows []string
	for j, l := range lines {
		if j == previewLines {
			rows = append(rows, fmt.Sprintf("%s   … %s%s", dimStyle, plural(len(lines)-j, "more line"), reset))
			break
		}
		if j == 0 {
			rows = append(rows, fmt.Sprintf("%s%c%s  %s", hintStyle, hints[i], reset, cut(l, width-3)))
		} else {
			rows = append(rows, "   "+cut(l, width-3))
		}
	}
	return rows
}

func cut(s string, width int) string {
	r := []rune(s)
	if width < 1 || len(r) <= width {
		return s
	}
	return string(r[:width-1]) + "…"
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// choice maps a key to a command index, or -1. An uppercase hint asks for the
// command without its "! " prefix.
func choice(key byte, count int) (int, bool) {
	if key == '\r' || key == '\n' {
		return 0, false
	}
	strip := key >= 'A' && key <= 'Z'
	if strip {
		key += 'a' - 'A'
	}
	i := strings.IndexByte(hints, key)
	if i >= count {
		return -1, strip
	}
	return i, strip
}

// stripBang removes the "! " that runs a command inside Claude Code from each line.
func stripBang(cmd string) string {
	lines := strings.Split(cmd, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimPrefix(l, "! ")
	}
	return strings.Join(lines, "\n")
}

// osc52 is the clipboard write that Herdr forwards from a plugin pane to the
// terminal of the attached client, also over ssh.
func osc52(text string) string {
	return "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\a"
}
