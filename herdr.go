package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"time"
)

type herdr struct{ socket string }

// call sends one request on a new connection. The plugin makes three calls at
// most, so a persistent connection buys nothing.
func (h herdr) call(method string, params, result any) error {
	conn, err := net.DialTimeout("unix", h.socket, 2*time.Second)
	if err != nil {
		return fmt.Errorf("connect to herdr: %w", err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	req, err := json.Marshal(map[string]any{"id": "claude-commands", "method": method, "params": params})
	if err != nil {
		return err
	}
	if _, err := conn.Write(append(req, '\n')); err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	var reply struct {
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(line, &reply); err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	if len(reply.Error) > 0 && string(reply.Error) != "null" {
		return fmt.Errorf("%s: %s", method, reply.Error)
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal(reply.Result, result)
}

type paneInfo struct {
	CWD          string `json:"cwd"`
	AgentSession *struct {
		Kind  string `json:"kind"`
		Value string `json:"value"`
	} `json:"agent_session"`
}

func (p paneInfo) sessionPath() string {
	if p.AgentSession != nil && p.AgentSession.Kind == "path" {
		return p.AgentSession.Value
	}
	return ""
}

func (h herdr) pane(id string) (paneInfo, error) {
	var res struct {
		Pane paneInfo `json:"pane"`
	}
	err := h.call("pane.get", map[string]string{"pane_id": id}, &res)
	return res.Pane, err
}

func (h herdr) visibleText(id string) (string, error) {
	var res struct {
		Read struct {
			Text string `json:"text"`
		} `json:"read"`
	}
	err := h.call("pane.read", map[string]any{"pane_id": id, "source": "visible", "format": "text", "strip_ansi": true}, &res)
	return res.Read.Text, err
}

// paste puts text at the prompt of a pane and does not submit it. It uses
// pane.send_input because pane.send_text has no bracketed paste, so each newline
// of a multiline command would act as Enter.
func (h herdr) paste(id, text string) error {
	return h.call("pane.send_input", map[string]string{"pane_id": id, "text": stripControl(text)}, nil)
}

func (h herdr) notify(title string) {
	_ = h.call("notification.show", map[string]string{"title": title}, nil)
}
