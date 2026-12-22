package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func line(typ, text string, sidechain bool) string {
	side := "false"
	if sidechain {
		side = "true"
	}
	return `{"type":"` + typ + `","isSidechain":` + side + `,"message":{"content":[{"type":"text","text":` + quote(text) + `}]}}`
}

func quote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	return `"` + r.Replace(s) + `"`
}

func writeFile(t *testing.T, path string, lines ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAssistantTexts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, path,
		`{"type":"mode","mode":"normal"}`,
		line("assistant", "first", false),
		line("user", "Run `! not-mine`", false),
		line("assistant", "subagent", true),
		`{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"x"},{"type":"tool_use","name":"Bash"}]}}`,
		`not json`,
		line("assistant", "second", false),
	)
	got, err := assistantTexts(path, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"first", "second"}; !reflect.DeepEqual(got, want) {
		t.Errorf("assistantTexts() = %q, want %q", got, want)
	}
}

func TestAssistantTextsReadsOnlyTheTail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	old := line("assistant", strings.Repeat("old ", 100), false)
	recent := line("assistant", "new", false)
	writeFile(t, path, old, recent)
	got, err := assistantTexts(path, int64(len(recent)+10))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"new"}; !reflect.DeepEqual(got, want) {
		t.Errorf("assistantTexts() = %q, want %q", got, want)
	}
}

func TestCommandsNewestFirst(t *testing.T) {
	texts := []string{"Run `! old`.", "Run `! mid`.\n```sh\nnew\n```"}
	got := commandsNewestFirst(texts, 10)
	if want := []string{"new", "! mid", "! old"}; !reflect.DeepEqual(got, want) {
		t.Errorf("commandsNewestFirst() = %q, want %q", got, want)
	}
	if got, want := commandsNewestFirst(texts, 2), []string{"new", "! mid"}; !reflect.DeepEqual(got, want) {
		t.Errorf("commandsNewestFirst() with limit 2 = %q, want %q", got, want)
	}
	repeated := commandsNewestFirst([]string{"Run `! a`, then `! b`, then `! a`."}, 10)
	if want := []string{"! a", "! b"}; !reflect.DeepEqual(repeated, want) {
		t.Errorf("repeat in one message = %q, want %q", repeated, want)
	}
	again := commandsNewestFirst([]string{"Run `! a`.", "Run `! a`."}, 10)
	if want := []string{"! a"}; !reflect.DeepEqual(again, want) {
		t.Errorf("duplicates across messages = %q, want %q", again, want)
	}
}

func TestProjectDir(t *testing.T) {
	got := projectDir("/home/u/.claude", "/Users/me/src/git.example.net/a_b/terraform")
	want := "/home/u/.claude/projects/-Users-me-src-git-example-net-a-b-terraform"
	if got != want {
		t.Errorf("projectDir() = %q, want %q", got, want)
	}
}

func TestPickTranscriptMatchesScreen(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.jsonl")
	b := filepath.Join(dir, "b.jsonl")
	writeFile(t, a, line("assistant", "SSO expired, so **nothing** in AWS can be checked yet.\n\n1. Run `! aws sso login --profile seetickets`", false))
	writeFile(t, b, line("assistant", "Something unrelated about Slack alert channels.", false))
	screen := "⏺ SSO expired, so nothing in AWS can be checked yet.\n\n  1. Run ! aws sso login --profile seetickets\n"
	if got := pickTranscript([]string{b, a}, screen); got != a {
		t.Errorf("pickTranscript() = %q, want %q", got, a)
	}
}

func TestFindTranscriptSearchesEveryClaudeDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	cwd := "/work/repo"
	personal := filepath.Join(projectDir(filepath.Join(home, ".claude"), cwd), "p.jsonl")
	work := filepath.Join(projectDir(filepath.Join(home, ".claude-work"), cwd), "w.jsonl")
	writeFile(t, personal, line("assistant", "Personal account answer about nothing.", false))
	writeFile(t, work, line("assistant", "Work account answer with the AWS login.", false))

	got, err := findTranscript("", cwd, "⏺ Work account answer with the AWS login.")
	if err != nil {
		t.Fatal(err)
	}
	if got != work {
		t.Errorf("findTranscript() = %q, want %q", got, work)
	}
	if got, _ := findTranscript(personal, cwd, ""); got != personal {
		t.Errorf("session path not preferred: %q", got)
	}
	if _, err := findTranscript("", "/no/such/repo", ""); err == nil {
		t.Error("want an error when no transcript exists")
	}
}

func TestClaudeDirsHasNoDuplicates(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, d := range []string{".claude", ".claude-work"} {
		if err := os.MkdirAll(filepath.Join(home, d, "projects"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude")+"/")
	want := []string{filepath.Join(home, ".claude"), filepath.Join(home, ".claude-work")}
	if got := claudeDirs(); !reflect.DeepEqual(got, want) {
		t.Errorf("claudeDirs() = %q, want %q", got, want)
	}
}

func TestPickTranscriptFallsBackToFirst(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.jsonl")
	b := filepath.Join(dir, "b.jsonl")
	writeFile(t, a, line("assistant", "alpha", false))
	writeFile(t, b, line("assistant", "beta", false))
	if got := pickTranscript([]string{b, a}, "nothing matches here at all"); got != b {
		t.Errorf("pickTranscript() = %q, want %q", got, b)
	}
}
