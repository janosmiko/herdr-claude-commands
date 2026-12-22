package main

import (
	"reflect"
	"testing"
)

func TestExtractCommands(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string
	}{
		{
			name: "multiline bash fence keeps line continuations",
			text: "Then run:\n\n```bash\naws ec2 describe-instances \\\n  --region us-east-1 \\\n  --output table\nkubectl get pods -A\n```\n",
			want: []string{"aws ec2 describe-instances \\\n  --region us-east-1 \\\n  --output table\nkubectl get pods -A"},
		},
		{
			name: "fence without a language counts as a command",
			text: "```\nmake test\n```",
			want: []string{"make test"},
		},
		{
			name: "non-shell fence is skipped",
			text: "```python\nprint(1)\n```\n```go\nfmt.Println()\n```",
			want: nil,
		},
		{
			name: "indented fence in a list item loses its indent",
			text: "1. Install:\n   ```sh\n   brew install jq\n     --verbose\n   ```",
			want: []string{"brew install jq\n  --verbose"},
		},
		{
			name: "tilde fence and info string with extras",
			text: "~~~zsh title=x\necho hi\n~~~",
			want: []string{"echo hi"},
		},
		{
			name: "console block keeps only prompt lines",
			text: "```console\n$ go test ./...\nok  pkg 0.1s\n$ go vet ./...\n```",
			want: []string{"go test ./...\ngo vet ./..."},
		},
		{
			name: "prompt prefix stripped when every line has it",
			text: "```bash\n$ cd /tmp\n$ ls\n```",
			want: []string{"cd /tmp\nls"},
		},
		{
			name: "bang inline code",
			text: "1. Run `! aws sso login --profile seetickets`",
			want: []string{"! aws sso login --profile seetickets"},
		},
		{
			name: "dollar inline code and run verb",
			text: "Try `$ npm ci`, then run `npm test`. Execute `make lint` too. The file `main.go` is fine.",
			want: []string{"npm ci", "npm test", "make lint"},
		},
		{
			name: "inline code with a flag needs no run verb",
			text: "- **OA-1:** your test of `argocd login argocd.example.com --grpc-web --sso`, `AWS_PROFILE=x aws s3 ls --recursive`, and `git log -n 3`",
			want: []string{"argocd login argocd.example.com --grpc-web --sso", "AWS_PROFILE=x aws s3 ls --recursive", "git log -n 3"},
		},
		{
			name: "inline code without a command and a flag is skipped",
			text: "The `--sso` flag, the `non-prod` cluster, `Vim Scrolloff`, `a - b`, and `Use the --sso flag`.",
			want: nil,
		},
		{
			name: "command column of a table",
			text: "| Task | Command | Expected |\n|---|:---:|---|\n| `cc-7` | `python3 /tmp/a.py` | `10 of 10 match` |\n| `cc-8` | `grep x f \\| wc -l` | `7` |\n\nThe `cc-7` task is next.",
			want: []string{"python3 /tmp/a.py", "grep x f | wc -l"},
		},
		{
			name: "table without a command column is skipped",
			text: "| Task | File |\n|---|---|\n| `cc-7` | `main.go` |",
			want: nil,
		},
		{
			name: "bang prefix of a fenced command is kept",
			text: "```\n! herdr plugin install x \\\n  --flag\n```",
			want: []string{"! herdr plugin install x \\\n  --flag"},
		},
		{
			name: "run as a noun before a number is not a command",
			text: "The workflow (run `48000811547`) is running. Then run `herdr server reload-config`.",
			want: []string{"herdr server reload-config"},
		},
		{
			name: "unclosed fence runs to the end",
			text: "Run `! first`.\n```bash\necho partial",
			want: []string{"! first", "echo partial"},
		},
		{
			name: "inline triple backticks are not a fence",
			text: "Try ```echo hi``` then `! ls`\n```echo hi``` then `! pwd`\nA ``code with ` inside`` and run `make`",
			want: []string{"! ls", "! pwd", "make"},
		},
		{
			name: "tab-indented fence",
			text: "\t```sh\n\tls\n\t```",
			want: []string{"ls"},
		},
		{
			name: "blank fence is ignored",
			text: "```bash\n\n```",
			want: nil,
		},
		{
			name: "order follows the text",
			text: "Run `! a`.\n```sh\nb\n```\nRun `! a` again.",
			want: []string{"! a", "b", "! a"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractCommands(tt.text)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("extractCommands() = %q, want %q", got, tt.want)
			}
		})
	}
}
