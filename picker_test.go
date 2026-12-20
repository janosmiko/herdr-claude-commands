package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestRender(t *testing.T) {
	cmds := []string{
		"make test",
		"a \\\n  b \\\n  c \\\n  d \\\n  e",
		"echo " + strings.Repeat("x", 40),
	}
	got, shown := render(cmds, 20, 100)
	if shown != 3 {
		t.Errorf("shown = %d, want 3", shown)
	}
	want := []string{
		header,
		"",
		hintStyle + "a" + reset + "  make test",
		hintStyle + "s" + reset + "  a \\",
		"     b \\",
		"     c \\",
		"     d \\",
		dimStyle + "   … 1 more line" + reset,
		hintStyle + "d" + reset + "  echo xxxxxxxxxxx…",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("render() =\n%q\nwant\n%q", got, want)
	}
}

func TestRenderShowsOnlyWholeCommandsThatFit(t *testing.T) {
	cmds := []string{"one", "two\nlines", "three"}
	got, shown := render(cmds, 40, 5)
	want := []string{
		header,
		"",
		hintStyle + "a" + reset + "  one",
		dimStyle + "   … 2 more commands do not fit" + reset,
	}
	if shown != 1 || !reflect.DeepEqual(got, want) {
		t.Errorf("render() = %q, %d, want %q, 1", got, shown, want)
	}
}

func TestRenderStripsControlCharacters(t *testing.T) {
	got, _ := render([]string{"echo \x1b]52;c;eA==\a\x7fok"}, 80, 10)
	if want := hintStyle + "a" + reset + "  echo ]52;c;eA==ok"; got[2] != want {
		t.Errorf("render() row = %q, want %q", got[2], want)
	}
}

func TestChoice(t *testing.T) {
	tests := []struct {
		key   byte
		want  int
		strip bool
	}{
		{'a', 0, false},
		{'s', 1, false},
		{'A', 0, true},
		{'S', 1, true},
		{'\r', 0, false},
		{'d', -1, false},
		{'D', -1, true},
		{'1', -1, false},
	}
	for _, tt := range tests {
		got, strip := choice(tt.key, 2)
		if got != tt.want || (got >= 0 && strip != tt.strip) {
			t.Errorf("choice(%q) = %d, %v, want %d, %v", tt.key, got, strip, tt.want, tt.strip)
		}
	}
}

func TestStripBang(t *testing.T) {
	tests := map[string]string{
		"! aws sso login":       "aws sso login",
		"! a \\\n  --flag\n! b": "a \\\n  --flag\nb",
		"make test":             "make test",
		"echo hi! there\n!b":    "echo hi! there\n!b",
	}
	for in, want := range tests {
		if got := stripBang(in); got != want {
			t.Errorf("stripBang(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOSC52(t *testing.T) {
	if got, want := osc52("a\nb"), "\x1b]52;c;YQpi\x07"; got != want {
		t.Errorf("osc52() = %q, want %q", got, want)
	}
}
