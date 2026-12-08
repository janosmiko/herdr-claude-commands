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
		key  byte
		want int
	}{
		{'a', 0},
		{'s', 1},
		{'\r', 0},
		{'d', -1},
		{'Z', -1},
	}
	for _, tt := range tests {
		if got := choice(tt.key, 2); got != tt.want {
			t.Errorf("choice(%q) = %d, want %d", tt.key, got, tt.want)
		}
	}
}

func TestOSC52(t *testing.T) {
	if got, want := osc52("a\nb"), "\x1b]52;c;YQpi\x07"; got != want {
		t.Errorf("osc52() = %q, want %q", got, want)
	}
}
