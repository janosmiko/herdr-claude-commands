# herdr-claude-commands

A [Herdr](https://herdr.dev) plugin that copies a shell command from the latest Claude Code answers in the focused pane. Multiline commands keep their line breaks.

Press the key, then press the hint letter of the command. Press the uppercase hint letter to also paste the command into the pane. The plugin does not press Enter. The command goes to the clipboard through OSC 52, so it also works over ssh.

## What counts as a command

- Fenced code blocks with no language or a shell language (`bash`, `sh`, `shell`, `zsh`, `fish`, `ksh`, `console`, `shell-session`, `terminal`)
- Inline code that starts with `! ` or `$ `, for example `` `! aws sso login` ``
- Inline code after "run" or "execute", for example ``run `make test` ``
- Inline code with a flag, for example `` `git log -n 3` ``

The prompt `$ ` goes away. In a block with prompts, only the prompt lines stay, because the other lines are output.

## Install

```sh
herdr plugin install janosmiko/herdr-claude-commands
```

Add a key to `~/.config/herdr/config.toml`:

```toml
[[keys.command]]
key = "prefix+shift+y"
type = "plugin_action"
command = "janosmiko.herdr-claude-commands.open"
description = "copy a Claude command"
```

Then run `herdr server reload-config`.

## Picker keys

| Key | Action |
|---|---|
| hint letter | Copy that command |
| `Shift` + hint letter | Copy and paste that command |
| `Enter` | Copy the newest command |
| `Esc`, `Ctrl-C` | Close |

## How it finds the answers

The plugin reads the Claude Code transcript, not the screen. Claude Code draws a fenced block as plain indented text, so the screen cannot show where a command starts and stops.

- If the Herdr Claude integration is installed (`herdr integration install claude`), Herdr gives the transcript path of the pane.
- If not, the plugin reads the 5 newest transcripts for the pane's cwd in `$CLAUDE_CONFIG_DIR` and every `~/.claude*` dir. It uses the transcript that contains the most lines of the visible screen.

## Develop

```sh
make build
herdr plugin link .
make check
```
