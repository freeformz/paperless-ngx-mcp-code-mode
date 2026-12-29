package main

import (
	"bytes"
	"errors"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/caarlos0/env/v11"
)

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

func TestResolveVersion(t *testing.T) {
	built := func(v string) *debug.BuildInfo { return &debug.BuildInfo{Main: debug.Module{Version: v}} }
	for _, tc := range []struct {
		name, stamped string
		info          *debug.BuildInfo
		want          string
	}{
		{"stamped wins", "1.2.3", built("v9.9.9"), "1.2.3"},
		{"stamped without build info", "0.0.0-dev", nil, "0.0.0-dev"},
		{"go install", "dev", built("v1.4.0"), "1.4.0"},
		{"pseudo-version", "dev", built("v0.0.0-20261201000000-abcdef123456+dirty"), "0.0.0-20261201000000-abcdef123456+dirty"},
		{"empty stamp", "", built("v1.4.0"), "1.4.0"},
		{"devel", "dev", built("(devel)"), "dev"},
		{"no module version", "dev", built(""), "dev"},
		{"no build info", "dev", nil, "dev"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveVersion(tc.stamped, tc.info, tc.info != nil); got != tc.want {
				t.Errorf("resolveVersion(%q) = %q, want %q", tc.stamped, got, tc.want)
			}
		})
	}
}

func TestVersionFlag(t *testing.T) {
	old := version
	t.Cleanup(func() { version = old })
	version = "1.2.3"

	var out bytes.Buffer
	cmd := rootCmd()
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--version"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "paperless-ngx-mcp-code-mode version 1.2.3\n"; got != want {
		t.Errorf("--version = %q, want %q", got, want)
	}
}
