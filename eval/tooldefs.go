package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"time"
)

// ToolDefs is the context cost of a server's tool definitions: what
// tools/list returns plus the server's instructions, as compact JSON.
type ToolDefs struct {
	Tools            int `json:"tools"`
	ToolBytes        int `json:"tool_bytes"`
	InstructionBytes int `json:"instruction_bytes"`
	// Tokens is (ToolBytes + InstructionBytes) / 4, a rough estimate that
	// is the same for every server and model.
	Tokens int `json:"tokens_estimate"`
}

// measureToolDefs starts the server, initializes it and lists its tools.
func measureToolDefs(ctx context.Context, command []string, env []string, dir string) (*ToolDefs, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Env = env
	cmd.Dir = dir
	cmd.WaitDelay = 5 * time.Second
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	defer cmd.Wait()
	defer in.Close()

	reqs := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"eval","version":"0"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
	}
	for _, r := range reqs {
		if _, err := io.WriteString(in, r+"\n"); err != nil {
			return nil, err
		}
	}
	defs := &ToolDefs{}
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 0, 1<<20), 32<<20)
	for got := 0; got < 2 && sc.Scan(); {
		var resp struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if json.Unmarshal(sc.Bytes(), &resp) != nil || resp.ID == 0 {
			continue
		}
		if resp.Error != nil {
			return nil, fmt.Errorf("request %d: %s", resp.ID, resp.Error)
		}
		got++
		switch resp.ID {
		case 1:
			var r struct {
				Instructions string `json:"instructions"`
			}
			if err := json.Unmarshal(resp.Result, &r); err != nil {
				return nil, err
			}
			defs.InstructionBytes = len(r.Instructions)
		case 2:
			var r struct {
				Tools []json.RawMessage `json:"tools"`
				Next  string            `json:"nextCursor"`
			}
			if err := json.Unmarshal(resp.Result, &r); err != nil {
				return nil, err
			}
			if r.Next != "" {
				return nil, fmt.Errorf("tools/list is paginated; the harness reads only the first page")
			}
			defs.Tools = len(r.Tools)
			for _, t := range r.Tools {
				b, err := compact(t)
				if err != nil {
					return nil, err
				}
				defs.ToolBytes += len(b)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if defs.Tools == 0 {
		return nil, fmt.Errorf("the server listed no tools")
	}
	defs.Tokens = (defs.ToolBytes + defs.InstructionBytes) / 4
	return defs, nil
}

func compact(raw json.RawMessage) ([]byte, error) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	return json.Marshal(v)
}
