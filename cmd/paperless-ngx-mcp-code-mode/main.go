// Command paperless-ngx-mcp-code-mode is a code-mode MCP server for
// Paperless-ngx. It exposes the whole REST API through three tools: search,
// describe and execute. See docs/PRD.md.
package main

import (
	"context"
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
	cmd := rootCmd()
	cmd.SetArgs(args)
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	if err := cmd.ExecuteContext(withEnviron(context.Background(), environ)); err != nil {
		return 1
	}
	return 0
}

func rootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "paperless-ngx-mcp-code-mode",
		Short: "Code-mode MCP server for Paperless-ngx",
		Long: "paperless-ngx-mcp-code-mode is a code-mode MCP server for Paperless-ngx. " +
			"It exposes the entire REST API through three tools: search, describe and execute.",
	}
	cmd.Version = version
	cmd.AddCommand(mcpCmd())
	return cmd
}

func mcpCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "mcp",
		Short: "Run the MCP server over stdio",
		Long: "Run the MCP server over stdio. It is configured through environment variables; " +
			"see the README. For now it checks the configuration, fetches the schema and exits.",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		PreRunE:      loadConfig,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := configFrom(cmd.Context())
			if err != nil {
				return err
			}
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

// The context keys for the environment run was given and the configuration
// loadConfig parsed from it.
type (
	environKey struct{}
	configKey  struct{}
)

// withEnviron returns ctx holding environ (in os.Environ form), for
// loadConfig.
func withEnviron(ctx context.Context, environ []string) context.Context {
	return context.WithValue(ctx, environKey{}, environ)
}

// loadConfig is the PreRunE of every command that needs the configuration.
// It parses the configuration from the environment in cmd's context, warns
// about unknown PAPERLESS_MCP_* variables, and stores the configuration in
// cmd's context for RunE to read with configFrom.
func loadConfig(cmd *cobra.Command, _ []string) error {
	environ, _ := cmd.Context().Value(environKey{}).([]string)
	cfg, err := env.ParseAsWithOptions[config.Config](env.Options{Environment: env.ToMap(environ)})
	if err != nil {
		return configError(err)
	}
	unknown, err := config.UnknownKeys(environ)
	if err != nil {
		return err
	}
	log := logger(cmd)
	for _, key := range unknown {
		log.Warn("ignoring unknown variable; is it a typo?", "key", key)
	}
	cmd.SetContext(context.WithValue(cmd.Context(), configKey{}, &cfg))
	return nil
}

// configFrom returns the configuration loadConfig stored in ctx.
func configFrom(ctx context.Context) (config.Config, error) {
	cfg, ok := ctx.Value(configKey{}).(*config.Config)
	if !ok {
		return config.Config{}, errors.New("no configuration in the context; the command needs PreRunE: loadConfig")
	}
	return *cfg, nil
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
