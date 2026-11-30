// Command paperless-ngx-mcp-code-mode is a code-mode MCP server for
// Paperless-ngx. It exposes the whole REST API through three tools: search,
// describe and execute. See docs/PRD.md.
package main

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/caarlos0/env/v11"
	"github.com/spf13/cobra"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/config"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperless"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/spec"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Environ(), os.Stdout, os.Stderr))
}

// run executes the CLI with args and environ (in os.Environ form) and
// returns the process exit code.
func run(args, environ []string, stdout, stderr io.Writer) int {
	cmd := rootCmd(environ)
	cmd.SetArgs(args)
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	if err := cmd.Execute(); err != nil {
		return 1
	}
	return 0
}

func rootCmd(environ []string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "paperless-ngx-mcp-code-mode",
		Short: "Code-mode MCP server for Paperless-ngx",
		Long: "paperless-ngx-mcp-code-mode is a code-mode MCP server for Paperless-ngx. " +
			"It exposes the entire REST API through three tools: search, describe and execute.",
	}
	cmd.Version = version
	cmd.AddCommand(mcpCmd(environ))
	return cmd
}

func mcpCmd(environ []string) *cobra.Command {
	var cfg config.Config
	return &cobra.Command{
		Use:   "mcp",
		Short: "Run the MCP server over stdio",
		Long: "Run the MCP server over stdio. It is configured through environment variables; " +
			"see the README. For now it checks the configuration, fetches the schema and exits.",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		PreRunE: func(cmd *cobra.Command, _ []string) (err error) {
			cfg, err = loadConfig(environ, logger(cmd))
			return err
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			log := logger(cmd)
			client := paperless.New(cfg.URL, cfg.Token, cfg.HTTPTimeout.D())
			schema, err := spec.Fetch(cmd.Context(), client)
			if err != nil {
				return err
			}
			log.Info("schema fetched", "url", cfg.URL.String(), "openapi", schema.OpenAPI,
				"api", schema.InfoVersion, "bytes", len(schema.Raw), "sha256", schema.SHA256)

			// The MCP server starts here (#8).
			return nil
		},
	}
}

// logger logs to the command's stderr: stdout belongs to the MCP protocol.
func logger(cmd *cobra.Command) *slog.Logger {
	return slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), nil))
}

// loadConfig parses the configuration from environ (in os.Environ form) and
// warns about unknown PAPERLESS_MCP_* variables. Commands that need the
// configuration call it from their PreRunE.
func loadConfig(environ []string, log *slog.Logger) (config.Config, error) {
	cfg, err := env.ParseAsWithOptions[config.Config](env.Options{Environment: env.ToMap(environ)})
	if err != nil {
		return cfg, configError(err)
	}
	unknown, err := config.UnknownKeys(environ)
	if err != nil {
		return cfg, err
	}
	for _, key := range unknown {
		log.Warn("ignoring unknown variable; is it a typo?", "key", key)
	}
	return cfg, nil
}

// configError lists every configuration problem env found, one per line.
func configError(err error) error {
	var agg env.AggregateError
	if !errors.As(err, &agg) {
		return fmt.Errorf("invalid configuration: %w", err)
	}
	lines := make([]string, len(agg.Errors))
	for i, e := range agg.Errors {
		lines[i] = "  " + e.Error()
	}
	return fmt.Errorf("invalid configuration:\n%s", strings.Join(lines, "\n"))
}
