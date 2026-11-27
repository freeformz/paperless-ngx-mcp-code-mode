package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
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

const testToken = "s3cret-token-value"

func schemaServer(t *testing.T, status int) *httptest.Server {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/schema.json")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Token "+testToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		w.Write(raw)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func runMCP(t *testing.T, environ ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run([]string{"mcp"}, environ, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestMCPFetchesSchema(t *testing.T) {
	srv := schemaServer(t, http.StatusOK)
	code, stdout, stderr := runMCP(t, "PAPERLESS_URL="+srv.URL, "PAPERLESS_TOKEN="+testToken, "PAPERLESS_MCP_READONLY=true")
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
}

func TestMCPInvalidConfig(t *testing.T) {
	code, _, stderr := runMCP(t, "PAPERLESS_MCP_EXEC_MEMORY=64MB")
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	for _, want := range []string{"invalid configuration:", "PAPERLESS_URL", "PAPERLESS_TOKEN", "64MB"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, stderr)
		}
	}
	if strings.Contains(stderr, "Usage:") {
		t.Errorf("a config error printed usage:\n%s", stderr)
	}
}

func TestMCPFetchFails(t *testing.T) {
	srv := schemaServer(t, http.StatusOK)
	code, _, stderr := runMCP(t, "PAPERLESS_URL="+srv.URL, "PAPERLESS_TOKEN=wrong-"+testToken)
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if !strings.Contains(stderr, "fetching schema: GET "+srv.URL+"/api/schema/") || !strings.Contains(stderr, "PAPERLESS_TOKEN was rejected") {
		t.Errorf("stderr lacks the fetch error:\n%s", stderr)
	}
	if strings.Contains(stderr, testToken) {
		t.Errorf("stderr leaks the token:\n%s", stderr)
	}
}
