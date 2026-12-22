package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// tailBytes caps how much of a transcript is read. Transcripts grow to tens of
// megabytes, and the commands worth copying are in the last answers.
const tailBytes = 4 << 20

// maxCandidates caps the transcripts that the cwd fallback compares to the screen.
const maxCandidates = 5

var nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

// findTranscript returns the Claude Code transcript of a pane. Herdr knows the
// path only when its Claude integration is installed. Without it, the newest
// transcripts of the pane's cwd compete on how much of the screen they contain.
func findTranscript(sessionPath, cwd, screen string) (string, error) {
	if sessionPath != "" {
		if _, err := os.Stat(sessionPath); err == nil {
			return sessionPath, nil
		}
	}
	if cwd == "" {
		return "", errors.New("the pane has no Claude session path and no cwd")
	}
	var dirs []string
	for _, c := range claudeDirs() {
		dirs = append(dirs, projectDir(c, cwd))
	}
	candidates := newestTranscripts(dirs, maxCandidates)
	if len(candidates) == 0 {
		return "", fmt.Errorf("no Claude Code transcript for %s", cwd)
	}
	return pickTranscript(candidates, screen), nil
}

// claudeDirs returns every Claude Code config dir. The pane's Claude can run
// with its own CLAUDE_CONFIG_DIR, for example ~/.claude-work for a second
// account, and the plugin cannot see that environment.
func claudeDirs() []string {
	var all []string
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		all = append(all, filepath.Clean(dir))
	}
	home, _ := os.UserHomeDir()
	found, _ := filepath.Glob(filepath.Join(home, ".claude*", "projects"))
	for _, p := range found {
		all = append(all, filepath.Dir(p))
	}
	// A duplicate dir would list its transcripts twice and push out other candidates.
	return dedupe(all)
}

// projectDir mirrors how Claude Code names a project folder: every character
// that is not a letter or a digit becomes a dash.
func projectDir(claude, cwd string) string {
	return filepath.Join(claude, "projects", nonAlnum.ReplaceAllString(cwd, "-"))
}

func newestTranscripts(dirs []string, limit int) []string {
	var paths []string
	for _, dir := range dirs {
		found, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
		paths = append(paths, found...)
	}
	mtime := make(map[string]int64, len(paths))
	for _, p := range paths {
		if info, err := os.Stat(p); err == nil {
			mtime[p] = info.ModTime().UnixNano()
		}
	}
	sort.Slice(paths, func(i, j int) bool { return mtime[paths[i]] > mtime[paths[j]] })
	return paths[:min(limit, len(paths))]
}

// pickTranscript returns the candidate whose answers contain the most screen
// lines. Ties and a screen that matches nothing go to the earlier candidate.
func pickTranscript(candidates []string, screen string) string {
	var lines []string
	for _, l := range strings.Split(screen, "\n") {
		l = squash(strings.TrimLeft(l, " ⏺●⎿❯>"))
		if len([]rune(l)) >= 15 {
			lines = append(lines, l)
		}
	}
	best, bestScore := candidates[0], 0
	for _, c := range candidates {
		texts, err := assistantTexts(c, tailBytes)
		if err != nil {
			continue
		}
		// The screen shows rendered markdown, so the markup characters go.
		body := squash(strings.NewReplacer("`", "", "**", "", "__", "").Replace(strings.Join(texts, "\n")))
		score := 0
		for _, l := range lines {
			if strings.Contains(body, l) {
				score++
			}
		}
		if score > bestScore {
			best, bestScore = c, score
		}
	}
	return best
}

func squash(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

type entry struct {
	Type        string `json:"type"`
	IsSidechain bool   `json:"isSidechain"`
	Message     struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type block struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// assistantTexts returns the text of the main agent's answers in the last
// maxBytes of a transcript, oldest first.
func assistantTexts(path string, maxBytes int64) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	r := bufio.NewReader(f)
	if info.Size() > maxBytes {
		if _, err := f.Seek(info.Size()-maxBytes, io.SeekStart); err != nil {
			return nil, err
		}
		r.Reset(f)
		// The seek lands inside a line, which is not valid JSON.
		if _, err := r.ReadBytes('\n'); err != nil {
			return nil, nil
		}
	}
	var texts []string
	for {
		raw, err := r.ReadBytes('\n')
		if t := entryText(raw); t != "" {
			texts = append(texts, t)
		}
		if err == io.EOF {
			return texts, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

func entryText(raw []byte) string {
	// Tool results make user lines large, so skip them before decoding.
	if !bytes.Contains(raw, []byte(`"type":"assistant"`)) {
		return ""
	}
	var e entry
	if json.Unmarshal(raw, &e) != nil || e.Type != "assistant" || e.IsSidechain {
		return ""
	}
	var blocks []block
	if json.Unmarshal(e.Message.Content, &blocks) != nil {
		return ""
	}
	var parts []string
	for _, b := range blocks {
		if b.Type == "text" && b.Text != "" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n\n")
}

// commandsNewestFirst returns up to limit commands, the last one in the text
// first. A repeated command takes the place of its last mention.
func commandsNewestFirst(texts []string, limit int) []string {
	seen := map[string]bool{}
	var out []string
	for i := len(texts) - 1; i >= 0 && len(out) < limit; i-- {
		for _, c := range slices.Backward(extractCommands(texts[i])) {
			if !seen[c] && len(out) < limit {
				seen[c] = true
				out = append(out, c)
			}
		}
	}
	return out
}
