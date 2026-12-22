package main

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// fakeHerdr answers each request with replies[method] on a unix socket, and
// copies the request to each of the channels.
func fakeHerdr(t *testing.T, replies map[string]string, requests ...chan<- string) herdr {
	t.Helper()
	dir, err := os.MkdirTemp("", "hc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	sock := filepath.Join(dir, "s")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(conn).ReadBytes('\n')
			for _, r := range requests {
				r <- string(line)
			}
			var req struct{ Method string }
			_ = json.Unmarshal(line, &req)
			_, _ = conn.Write([]byte(replies[req.Method] + "\n"))
			_ = conn.Close()
		}
	}()
	return herdr{socket: sock}
}

func TestCommandsOfUsesTheSessionPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, path, line("assistant", "Run `! make test`.\n```bash\ngo vet \\\n  ./...\n```", false))
	session, _ := json.Marshal(path)
	h := fakeHerdr(t, map[string]string{
		"pane.get":  `{"id":"x","result":{"pane":{"cwd":"/nowhere","agent_session":{"kind":"path","value":` + string(session) + `}}}}`,
		"pane.read": `{"id":"x","result":{"read":{"text":"screen"}}}`,
	})
	got, err := commandsOf(h, "w1:p1")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"go vet \\\n  ./...", "! make test"}; !reflect.DeepEqual(got, want) {
		t.Errorf("commandsOf() = %q, want %q", got, want)
	}
}

func TestOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, path, line("assistant", "Run `! make test`.", false))
	session, _ := json.Marshal(path)
	replies := map[string]string{
		"pane.get":          `{"id":"x","result":{"pane":{"agent_session":{"kind":"path","value":` + string(session) + `}}}}`,
		"pane.read":         `{"id":"x","result":{"read":{"text":""}}}`,
		"plugin.pane.open":  `{"id":"x","result":{"type":"ok"}}`,
		"notification.show": `{"id":"x","result":{"type":"notification_show"}}`,
	}
	t.Setenv("HERDR_PLUGIN_CONTEXT_JSON", `{"focused_pane_id":"w1:p1"}`)
	if err := open(fakeHerdr(t, replies)); err != nil {
		t.Errorf("open() = %v", err)
	}

	writeFile(t, path, line("assistant", "No commands here.", false))
	if err := open(fakeHerdr(t, replies)); err != nil {
		t.Errorf("open() without commands = %v", err)
	}

	t.Setenv("HERDR_PLUGIN_CONTEXT_JSON", "")
	if err := open(fakeHerdr(t, replies)); err == nil {
		t.Error("open() without a focused pane wants an error")
	}
}

func TestPasteSendsOneInputWithoutControlCharacters(t *testing.T) {
	requests := make(chan string, 1)
	h := fakeHerdr(t, map[string]string{"pane.send_input": `{"id":"x","result":{"type":"ok"}}`}, requests)
	if err := h.paste("w1:p1", "! a \\\n\tb\x1b[201~\r"); err != nil {
		t.Fatal(err)
	}
	var req struct {
		Method string
		Params struct {
			PaneID string `json:"pane_id"`
			Text   string
			Keys   []string
		}
	}
	if err := json.Unmarshal([]byte(<-requests), &req); err != nil {
		t.Fatal(err)
	}
	if req.Method != "pane.send_input" || req.Params.PaneID != "w1:p1" || len(req.Params.Keys) != 0 {
		t.Errorf("request = %+v", req)
	}
	if want := "! a \\\n\tb[201~"; req.Params.Text != want {
		t.Errorf("text = %q, want %q", req.Params.Text, want)
	}
}

func TestCallReturnsHerdrErrors(t *testing.T) {
	h := fakeHerdr(t, map[string]string{
		"pane.get": `{"id":"x","error":{"code":"pane_not_found","message":"pane w1:p9 not found"}}`,
	})
	if _, err := commandsOf(h, "w1:p9"); err == nil {
		t.Error("want the herdr error")
	}
	if err := (herdr{socket: "/no/such/socket"}).call("pane.get", nil, nil); err == nil {
		t.Error("want a connect error")
	}
}
