package main

import (
	"regexp"
	"strings"
)

// shellLangs are the fence languages that hold commands. A fence with no
// language counts too, because Claude Code often leaves it out for commands.
var shellLangs = map[string]bool{
	"": true, "bash": true, "sh": true, "shell": true, "zsh": true, "fish": true,
	"ksh": true, "console": true, "shell-session": true, "terminal": true,
}

var (
	runVerb        = regexp.MustCompile(`(?i)\b(run|execute)\s*:?\s*$`)
	commandStart   = regexp.MustCompile(`^[A-Za-z./~]`)
	flagCommand    = regexp.MustCompile(`^([a-z./~]|[A-Z_]+=)\S*\s(.*\s)?--?[A-Za-z]`)
	tableDelimiter = regexp.MustCompile(`^\|?(\s*:?-+:?\s*\|)+\s*(:?-+:?\s*)?$`)
)

// extractCommands returns the shell commands in one markdown message, in text order.
func extractCommands(text string) []string {
	var out []string
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		if col := commandColumn(lines, i); col >= 0 {
			i += 2
			for ; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|"); i++ {
				if cells := tableCells(lines[i]); col < len(cells) {
					out = append(out, cellCommands(cells[col])...)
				}
			}
			i--
			continue
		}
		indent, marker, lang, ok := openFence(lines[i])
		if !ok {
			out = append(out, inlineCommands(lines[i])...)
			continue
		}
		end := closeFence(lines, i+1, marker)
		if end < 0 {
			// CommonMark runs an unclosed fence to the end of the text.
			end = len(lines)
		}
		if shellLangs[lang] {
			if cmd := blockCommand(lines[i+1:end], indent); cmd != "" {
				out = append(out, cmd)
			}
		}
		i = end
	}
	return out
}

func openFence(line string) (indent int, marker, lang string, ok bool) {
	trimmed := strings.TrimLeft(line, " \t")
	indent = len(line) - len(trimmed)
	for _, m := range []string{"```", "~~~"} {
		if strings.HasPrefix(trimmed, m) {
			n := len(trimmed) - len(strings.TrimLeft(trimmed, m[:1]))
			// A backtick in the info string makes it an inline code span, not a fence.
			if m == "```" && strings.Contains(trimmed[n:], "`") {
				return 0, "", "", false
			}
			info := strings.Fields(trimmed[n:])
			if len(info) > 0 {
				lang = strings.ToLower(info[0])
			}
			return indent, trimmed[:n], lang, true
		}
	}
	return 0, "", "", false
}

// closeFence returns the index of the line that closes the fence, or -1.
func closeFence(lines []string, from int, marker string) int {
	for j := from; j < len(lines); j++ {
		t := strings.TrimSpace(lines[j])
		if strings.HasPrefix(t, marker) && strings.Trim(t, marker[:1]) == "" {
			return j
		}
	}
	return -1
}

// blockCommand removes the list indent of the fence and any "$ " prompts. A
// block with prompts mixes commands and output, so only the prompt lines stay.
func blockCommand(body []string, indent int) string {
	lines := make([]string, 0, len(body))
	prompted := false
	for _, l := range body {
		l = strings.TrimRight(l, " \t\r")
		n := len(l) - len(strings.TrimLeft(l, " \t"))
		l = l[min(n, indent):]
		if strings.HasPrefix(l, "$ ") {
			prompted = true
		}
		lines = append(lines, l)
	}
	if prompted {
		kept := lines[:0]
		for _, l := range lines {
			if after, ok := strings.CutPrefix(l, "$ "); ok {
				kept = append(kept, after)
			}
		}
		lines = kept
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

func inlineCommands(line string) []string {
	var out []string
	for _, s := range codeSpans(line) {
		code := strings.TrimSpace(line[s[1]:s[2]])
		switch {
		case strings.HasPrefix(code, "! "):
		case strings.HasPrefix(code, "$ "):
			code = strings.TrimSpace(code[2:])
		case flagCommand.MatchString(code):
		// "run" is also a noun, as in "(run `48000811547`)", so an ID does not count.
		case !runVerb.MatchString(line[:s[0]]) || !commandStart.MatchString(code):
			continue
		}
		if code != "" {
			out = append(out, code)
		}
	}
	return out
}

// commandColumn returns the "Command" column index of a table header, or -1.
// A cell has no "run" before its code, so only the column name marks a command.
// shortcut: needs a leading "|", add pipeless GFM rows if Claude starts using them.
func commandColumn(lines []string, i int) int {
	if i+1 >= len(lines) || !strings.HasPrefix(strings.TrimSpace(lines[i]), "|") ||
		!tableDelimiter.MatchString(strings.TrimSpace(lines[i+1])) {
		return -1
	}
	for c, h := range tableCells(lines[i]) {
		if strings.Contains(strings.ToLower(h), "command") {
			return c
		}
	}
	return -1
}

// tableCells splits a table row. GFM writes a pipe inside a cell as "\|".
func tableCells(row string) []string {
	row = strings.TrimSpace(row)
	row = strings.TrimSuffix(strings.TrimPrefix(row, "|"), "|")
	cells := strings.Split(strings.ReplaceAll(row, `\|`, "\x00"), "|")
	for i, c := range cells {
		cells[i] = strings.ReplaceAll(c, "\x00", "|")
	}
	return cells
}

func cellCommands(cell string) []string {
	var out []string
	for _, s := range codeSpans(cell) {
		code := strings.TrimSpace(cell[s[1]:s[2]])
		if strings.HasPrefix(code, "$ ") {
			code = strings.TrimSpace(code[2:])
		}
		if code != "" {
			out = append(out, code)
		}
	}
	return out
}

// codeSpans returns the span start, content start, and content end of each
// inline code span. As in CommonMark, a span closes at the next backtick run
// of the same length, so “a ` b“ is one span.
func codeSpans(line string) [][3]int {
	var spans [][3]int
	for i := 0; i < len(line); {
		if line[i] != '`' {
			i++
			continue
		}
		n := backticks(line[i:])
		closed := false
		for j := i + n; j < len(line); {
			if line[j] != '`' {
				j++
				continue
			}
			m := backticks(line[j:])
			if m == n {
				spans = append(spans, [3]int{i, i + n, j})
				i, closed = j+m, true
				break
			}
			j += m
		}
		if !closed {
			i += n
		}
	}
	return spans
}

func backticks(s string) int {
	return len(s) - len(strings.TrimLeft(s, "`"))
}

func dedupe(cmds []string) []string {
	seen := make(map[string]bool, len(cmds))
	var out []string
	for _, c := range cmds {
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}
