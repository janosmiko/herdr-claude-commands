// Command herdr-claude-commands copies a shell command from the latest Claude
// Code answers in a Herdr pane. `open` finds the commands and opens a popup
// with the picker. The picker runs in that popup.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"
)

const (
	pluginID = "janosmiko.herdr-claude-commands"
	// commandsEnv carries the commands from the open action to the popup.
	commandsEnv = "HERDR_CLAUDE_COMMANDS"
	// paneEnv carries the pane to paste into, because the popup has the focus.
	paneEnv = "HERDR_CLAUDE_COMMANDS_PANE"
)

func main() {
	h := herdr{socket: os.Getenv("HERDR_SOCKET_PATH")}
	var err error
	if len(os.Args) > 1 && os.Args[1] == "open" {
		err = open(h)
	} else {
		err = pick(h)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "herdr-claude-commands:", err)
		os.Exit(1)
	}
}

func open(h herdr) error {
	var ctx struct {
		PaneID string `json:"focused_pane_id"`
	}
	if err := json.Unmarshal([]byte(os.Getenv("HERDR_PLUGIN_CONTEXT_JSON")), &ctx); err != nil || ctx.PaneID == "" {
		return errors.New("no focused pane in HERDR_PLUGIN_CONTEXT_JSON, run this through the plugin action")
	}
	cmds, err := commandsOf(h, ctx.PaneID)
	if err != nil {
		h.notify("Claude commands: " + err.Error())
		return err
	}
	if len(cmds) == 0 {
		h.notify("Claude commands: no command in the latest answers")
		return nil
	}
	data, err := json.Marshal(cmds)
	if err != nil {
		return err
	}
	return h.call("plugin.pane.open", map[string]any{
		"plugin_id":  pluginID,
		"entrypoint": "picker",
		"placement":  "popup",
		"width":      "80%",
		"height":     "60%",
		"focus":      true,
		"env":        map[string]string{commandsEnv: string(data), paneEnv: ctx.PaneID},
	}, nil)
}

func commandsOf(h herdr, paneID string) ([]string, error) {
	pane, err := h.pane(paneID)
	if err != nil {
		return nil, err
	}
	// The screen only picks between transcripts, so a failed read is not fatal.
	screen, _ := h.visibleText(paneID)
	path, err := findTranscript(pane.sessionPath(), pane.CWD, screen)
	if err != nil {
		return nil, err
	}
	texts, err := assistantTexts(path, tailBytes)
	if err != nil {
		return nil, err
	}
	return commandsNewestFirst(texts, len(hints)), nil
}

func pick(h herdr) error {
	var cmds []string
	if err := json.Unmarshal([]byte(os.Getenv(commandsEnv)), &cmds); err != nil {
		return fmt.Errorf("read %s: %w", commandsEnv, err)
	}
	fd := int(os.Stdin.Fd())
	state, err := term.MakeRaw(fd)
	if err != nil {
		return err
	}
	defer func() { _ = term.Restore(fd, state) }()
	width, height, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil {
		width, height = 80, 24
	}
	// Raw mode turns off the newline translation, so rows end in \r\n.
	rows, shown := render(cmds, width, height)
	fmt.Print("\x1b[?25l\x1b[2J\x1b[H" + strings.Join(rows, "\r\n"))
	defer fmt.Print("\x1b[?25h")

	buf := make([]byte, 16)
	for {
		n, err := os.Stdin.Read(buf)
		if err != nil {
			return err
		}
		// Esc, Ctrl-C, and the start of an arrow key close the picker.
		if n == 0 || buf[0] == 0x1b || buf[0] == 0x03 {
			return nil
		}
		if i, paste := choice(buf[0], shown); i >= 0 {
			cmd := cmds[i]
			fmt.Print(osc52(cmd))
			msg := "Copied the command"
			if paste {
				if err := h.paste(os.Getenv(paneEnv), cmd); err != nil {
					h.notify("Copied the command, but the paste failed: " + err.Error())
					return err
				}
				msg = "Copied and pasted the command"
			}
			if n := strings.Count(cmd, "\n") + 1; n > 1 {
				msg += fmt.Sprintf(" (%d lines)", n)
			}
			h.notify(msg)
			return nil
		}
	}
}
