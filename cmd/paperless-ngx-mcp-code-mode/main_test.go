package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/caarlos0/env/v11"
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
			code := run(tt.args, &out, &out)
			if code != tt.wantCode {
				t.Errorf("run(%q) = %d, want %d; output:\n%s", tt.args, code, tt.wantCode, out.String())
			}
			if !strings.Contains(out.String(), tt.wantOut) {
				t.Errorf("run(%q) output does not contain %q:\n%s", tt.args, tt.wantOut, out.String())
			}
		})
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
