package main

import (
	"bytes"
	"strings"
	"testing"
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
		// Cobra prints only the long description (no "Usage:" block) while the
		// root command has no subcommands; the mcp subcommand arrives with #8.
		{name: "help flag", args: []string{"--help"}, wantCode: 0, wantOut: "entire REST API"},
		{name: "unknown flag", args: []string{"--no-such-flag"}, wantCode: 1, wantOut: "unknown flag"},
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
