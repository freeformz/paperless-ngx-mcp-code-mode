package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/caarlos0/env/v11"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperlesstest"
)

func TestRun(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantCode int
		wantOut  string
	}{
		{name: "version", args: []string{"--version"}, wantCode: 0, wantOut: "version " + version},
		{name: "bare run prints help", args: nil, wantCode: 0, wantOut: "search, describe and execute"},
		{name: "help lists mcp", args: []string{"--help"}, wantCode: 0, wantOut: "mcp         Run the MCP server over stdio"},
		{name: "unknown flag", args: []string{"--no-such-flag"}, wantCode: 1, wantOut: "unknown flag"},
		{name: "mcp takes no args", args: []string{"mcp", "extra"}, wantCode: 1, wantOut: "unknown command"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			code := run(tt.args, nil, &out, &out)
			if code != tt.wantCode {
				t.Errorf("run(%q) = %d, want %d; output:\n%s", tt.args, code, tt.wantCode, out.String())
			}
			if !strings.Contains(out.String(), tt.wantOut) {
				t.Errorf("run(%q) output does not contain %q:\n%s", tt.args, tt.wantOut, out.String())
			}
		})
	}
}

func runMCP(t *testing.T, environ ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run([]string{"mcp"}, environ, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// TestMCP runs the mcp command against the real image.
func TestMCP(t *testing.T) {
	p := paperlesstest.Start(t)

	t.Run("fetches the schema", func(t *testing.T) {
		code, stdout, stderr := runMCP(t, "PAPERLESS_URL="+p.URL, "PAPERLESS_TOKEN="+p.Token, "PAPERLESS_MCP_READONLY=true")
		if code != 0 {
			t.Fatalf("exit %d; stderr:\n%s", code, stderr)
		}
		if stdout != "" {
			t.Errorf("wrote to stdout, which belongs to MCP: %q", stdout)
		}
		for _, want := range []string{"schema fetched", "api=\"6.0.0 (10)\"", "sha256=", `key=PAPERLESS_MCP_READONLY`} {
			if !strings.Contains(stderr, want) {
				t.Errorf("stderr lacks %q:\n%s", want, stderr)
			}
		}
	})

	t.Run("wrong token", func(t *testing.T) {
		const token = "not-a-real-token-value"
		code, _, stderr := runMCP(t, "PAPERLESS_URL="+p.URL, "PAPERLESS_TOKEN="+token)
		if code != 1 {
			t.Fatalf("exit %d, want 1", code)
		}
		if !strings.Contains(stderr, "fetching schema: GET "+p.URL+"/api/schema/") || !strings.Contains(stderr, "PAPERLESS_TOKEN was rejected") {
			t.Errorf("stderr lacks the fetch error:\n%s", stderr)
		}
		if strings.Contains(stderr, token) {
			t.Errorf("stderr leaks the token:\n%s", stderr)
		}
	})
}

func TestMCPInvalidConfigExits(t *testing.T) {
	code, stdout, stderr := runMCP(t)
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if stdout != "" || !strings.Contains(stderr, "invalid configuration:") {
		t.Errorf("stdout %q, stderr:\n%s", stdout, stderr)
	}
	if strings.Contains(stderr, "Usage:") {
		t.Errorf("a config error printed usage:\n%s", stderr)
	}
}

func TestConfigFromWithoutLoadConfig(t *testing.T) {
	if _, err := configFrom(t.Context()); err == nil || !strings.Contains(err.Error(), "PreRunE: loadConfig") {
		t.Errorf("configFrom() = %v, want an error naming loadConfig", err)
	}
}

func TestConfigError(t *testing.T) {
	err := configError(env.AggregateError{Errors: []error{errors.New("first problem"), errors.New("second problem")}})
	if got, want := err.Error(), "invalid configuration:\n  first problem\n  second problem"; got != want {
		t.Errorf("configError() = %q, want %q", got, want)
	}
	other := errors.New("not aggregated")
	err = configError(other)
	if !errors.Is(err, other) || err.Error() != "invalid configuration: not aggregated" {
		t.Errorf("configError() = %q", err)
	}
}
