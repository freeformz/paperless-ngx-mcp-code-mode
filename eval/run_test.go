package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeCLI writes a shell script that stands in for an agent CLI: it prints
// events and then runs tail, so a test can make it end or hang.
func fakeCLI(t *testing.T, events []string, tail string) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("#!/bin/sh\ncat <<'EOF'\n")
	for _, e := range events {
		b.WriteString(e)
		b.WriteString("\n")
	}
	b.WriteString("EOF\n")
	b.WriteString(tail)
	b.WriteString("\n")
	path := filepath.Join(t.TempDir(), "cli")
	if err := os.WriteFile(path, []byte(b.String()), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

const (
	evTurn   = `{"type":"assistant","message":{"id":"%s","content":[{"type":"tool_use","name":"mcp__paperless__execute"}]},"parent_tool_use_id":null}`
	evResult = `{"type":"result","subtype":"success","result":"11","num_turns":2,"usage":{"input_tokens":5,"cache_read_input_tokens":10,"output_tokens":3}}`
)

func turn(id string) string { return strings.Replace(evTurn, "%s", id, 1) }

func TestRunAgent(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("needs sh")
	}
	run := func(cli string, timeout time.Duration, maxTurns int) Outcome {
		ctx, cancel := context.WithTimeout(t.Context(), timeout)
		defer cancel()
		var transcript strings.Builder
		o := runAgent(ctx, AgentRun{
			Agent: Agent{Kind: "claude", CLI: cli}, Prompt: "p", WorkDir: t.TempDir(),
			Command: []string{"srv"}, MaxTurns: maxTurns, Transcript: &transcript,
		})
		if o.Metrics.Turns > 0 && transcript.Len() == 0 {
			t.Error("no transcript")
		}
		return o
	}

	t.Run("finishes", func(t *testing.T) {
		o := run(fakeCLI(t, []string{turn("a"), turn("b"), evResult}, ""), time.Minute, 30)
		if o.Error != "" || o.Answer != "11" || o.Metrics.ToolCalls != 2 || o.Metrics.InputTokens != 15 {
			t.Errorf("outcome = %+v", o)
		}
	})
	t.Run("turn cap", func(t *testing.T) {
		o := run(fakeCLI(t, []string{turn("a"), turn("b"), turn("c")}, "exec sleep 30"), time.Minute, 2)
		if o.Error != "more than 2 turns" {
			t.Errorf("error = %q", o.Error)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		o := run(fakeCLI(t, []string{turn("a")}, "exec sleep 30"), 500*time.Millisecond, 30)
		if o.Error != "timed out" {
			t.Errorf("error = %q", o.Error)
		}
	})
	t.Run("cli fails", func(t *testing.T) {
		o := run(fakeCLI(t, nil, "echo broken >&2; exit 3"), time.Minute, 30)
		if !strings.Contains(o.Error, "exit status 3") || !strings.Contains(o.Error, "broken") {
			t.Errorf("error = %q", o.Error)
		}
	})
	t.Run("no cli", func(t *testing.T) {
		o := run(filepath.Join(t.TempDir(), "missing"), time.Minute, 30)
		if o.Error == "" {
			t.Error("no error")
		}
	})
}

func TestMeasureToolDefs(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("needs sh")
	}
	// A server that answers initialize and tools/list, in that order.
	script := `read a; echo '{"jsonrpc":"2.0","id":1,"result":{"instructions":"abcd"}}'; read b; read c; ` +
		`echo 'not json'; echo '{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"x"}, {"name": "y"}]}}'; cat >/dev/null`
	defs, err := measureToolDefs(t.Context(), []string{"sh", "-c", script}, os.Environ(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	want := ToolDefs{Tools: 2, ToolBytes: len(`{"name":"x"}`) * 2, InstructionBytes: 4}
	want.Tokens = (want.ToolBytes + want.InstructionBytes) / 4
	if *defs != want {
		t.Errorf("defs = %+v, want %+v", *defs, want)
	}

	failing := `read a; echo '{"jsonrpc":"2.0","id":1,"error":{"code":1,"message":"no"}}'; cat >/dev/null`
	if _, err := measureToolDefs(t.Context(), []string{"sh", "-c", failing}, os.Environ(), t.TempDir()); err == nil {
		t.Error("an error response measured")
	}
}

func TestBuildServers(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("needs git")
	}
	repo := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git("init", "-q")
	if err := os.WriteFile(filepath.Join(repo, "v.txt"), []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-qm", "one")
	git("tag", "v1")
	if err := os.WriteFile(filepath.Join(repo, "v.txt"), []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}

	bin := t.TempDir()
	built, err := buildServers(t.Context(), []Server{{
		Name: "old", Repo: repo, Ref: "v1",
		Build:   []string{"cp", "v.txt", "{{.BinDir}}/built.txt"},
		Command: []string{"{{.BinDir}}/srv"},
	}}, t.TempDir(), bin)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(bin, "built.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "one" {
		t.Errorf("built from %q, want the tagged %q", got, "one")
	}
	if built[0].vars.SrcDir == "" || built[0].vars.BinDir != bin {
		t.Errorf("vars = %+v", built[0].vars)
	}
	t.Cleanup(func() { os.RemoveAll(built[0].vars.SrcDir) })

	if _, err := buildServers(t.Context(), []Server{{Name: "x", Build: []string{"false"}, Command: []string{"x"}}}, t.TempDir(), bin); err == nil {
		t.Error("a failing build succeeded")
	}
}
