package config

import (
	"reflect"
	"slices"
	"testing"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/policy"
)

func TestUnknownKeys(t *testing.T) {
	environ := []string{
		"HOME=/home/me",
		"PAPERLESS_URL=https://host",
		"PAPERLESS_TOKEN=x",
		"PAPERLESS_MCP_POLICIES=NONE",
		"PAPERLESS_MCP_READ_ONLY=true",
		"PAPERLESS_MCP_EXEC_TIMEOUT=10s",
		"PAPERLESS_MCP_READONLY=true",
		"PAPERLESS_MCP_EXEC_MEMROY=1MiB",
		"PAPERLESS_MCP_READONLY=false",
		"PAPERLESS_MCP_NOVALUE",
		"PAPERLESS_OTHER=ignored: no PAPERLESS_MCP_ prefix",
	}
	got, err := UnknownKeys(environ)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"PAPERLESS_MCP_EXEC_MEMROY", "PAPERLESS_MCP_NOVALUE", "PAPERLESS_MCP_READONLY", "PAPERLESS_MCP_READ_ONLY"}
	if !slices.Equal(got, want) {
		t.Errorf("UnknownKeys() = %q, want %q", got, want)
	}
}

func TestUnknownKeysAcceptsEveryConfigKey(t *testing.T) {
	keys := []string{
		"PAPERLESS_MCP_POLICIES",
		"PAPERLESS_MCP_CACHE_DIR",
		"PAPERLESS_MCP_DOWNLOAD_DIR",
		"PAPERLESS_MCP_UPLOAD_DIRS",
		"PAPERLESS_MCP_HTTP_TIMEOUT",
		"PAPERLESS_MCP_EXEC_TIMEOUT",
		"PAPERLESS_MCP_EXEC_MAX_CALLS",
		"PAPERLESS_MCP_EXEC_RESULT_MAX_BYTES",
		"PAPERLESS_MCP_EXEC_LOG_MAX_BYTES",
	}
	var environ []string
	for _, k := range keys {
		environ = append(environ, k+"=x")
	}
	got, err := UnknownKeys(environ)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("UnknownKeys() flagged documented keys: %q", got)
	}
}

// TestPoliciesDefault keeps the envDefault in step with the policy package's
// built-in list, which describe and the refusal message assume.
func TestPoliciesDefault(t *testing.T) {
	f, ok := reflect.TypeFor[Config]().FieldByName("Policies")
	if !ok {
		t.Fatal("no Policies field")
	}
	if got := f.Tag.Get("envDefault"); got != policy.DefaultText {
		t.Errorf("envDefault %q, want %q", got, policy.DefaultText)
	}
}
