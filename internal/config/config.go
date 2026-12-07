// Package config holds the server's configuration, read from environment
// variables. The CLI's loadConfig hook loads it with
// env.ParseAs[config.Config]() from github.com/caarlos0/env/v11; nothing else
// in the program reads the environment.
//
// Validation lives in the field types: each one checks its value in
// UnmarshalText, which env calls for set values and for envDefault values
// alike, so an invalid configuration fails inside env's parse. A variable
// that is set but empty counts as unset.
//
// Field types must not be struct kinds with exported fields, and slices must
// not have struct elements: env recurses into those as nested configuration.
package config

import (
	"fmt"
	"slices"
	"strings"

	"github.com/caarlos0/env/v11"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/policy"
)

// Config is the whole server configuration. See docs/PRD.md section 5.5.
type Config struct {
	URL   BaseURL `env:"PAPERLESS_URL,required,notEmpty"`
	Token Token   `env:"PAPERLESS_TOKEN,required,notEmpty,unset"`

	// Policies are the call policies every api.* call must satisfy. The
	// default, read-only|op.onlyReads, refuses every write but the POSTs
	// that only read; setting the variable replaces it, and NONE allows
	// every call.
	Policies policy.Set `env:"PAPERLESS_MCP_POLICIES" envDefault:"read-only|op.onlyReads"`

	// CacheDir is empty when unset; the spec cache then picks a default (#7).
	CacheDir AbsPath `env:"PAPERLESS_MCP_CACHE_DIR"`
	// DownloadDir is empty when unset; downloads then go to a temporary
	// directory that is removed on shutdown. See files.OpenDownloads.
	DownloadDir AbsPath `env:"PAPERLESS_MCP_DOWNLOAD_DIR"`
	// UploadDirs is nil when unset, which disables uploads.
	UploadDirs UploadDirs `env:"PAPERLESS_MCP_UPLOAD_DIRS"`

	HTTPTimeout PositiveDuration `env:"PAPERLESS_MCP_HTTP_TIMEOUT" envDefault:"30s"`

	Exec Exec `envPrefix:"PAPERLESS_MCP_EXEC_"`
}

// Exec holds the limits for one execute call. There is no memory limit:
// users bound the server's memory with their OS's own tools.
type Exec struct {
	Timeout        PositiveDuration `env:"TIMEOUT" envDefault:"30s"`
	MaxCalls       PositiveInt      `env:"MAX_CALLS" envDefault:"200"`
	ResultMaxBytes OutputSize       `env:"RESULT_MAX_BYTES" envDefault:"24KiB"`
	LogMaxBytes    OutputSize       `env:"LOG_MAX_BYTES" envDefault:"8KiB"`
}

// keyPrefix is the prefix of the server's own variables, the ones
// UnknownKeys checks. PAPERLESS_URL and PAPERLESS_TOKEN don't have it.
const keyPrefix = "PAPERLESS_MCP_"

// UnknownKeys returns the sorted names of the PAPERLESS_MCP_* variables in
// environ (in os.Environ form, KEY=value) that Config doesn't read. They are
// usually typos, which would otherwise be ignored silently. The error is
// only possible if Config's env tags are malformed.
func UnknownKeys(environ []string) ([]string, error) {
	params, err := env.GetFieldParams(&Config{})
	if err != nil {
		return nil, fmt.Errorf("reading Config's env tags: %w", err)
	}
	known := make(map[string]bool, len(params))
	for _, p := range params {
		known[p.Key] = true
	}
	var unknown []string
	for _, kv := range environ {
		key, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(key, keyPrefix) && !known[key] {
			unknown = append(unknown, key)
		}
	}
	slices.Sort(unknown)
	return slices.Compact(unknown), nil
}
