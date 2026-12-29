// Command paperless-ngx-mcp-code-mode is a code-mode MCP server for
// Paperless-ngx. It exposes the whole REST API through three tools: search,
// describe and execute. See docs/PRD.md.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/caarlos0/env/v11"
	mcpserver "github.com/mark3labs/mcp-go/server"
	"github.com/spf13/cobra"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/binding"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/config"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/files"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperless"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/policy"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/sandbox"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/search"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/server"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/spec"
)

// version is set at build time with -ldflags "-X main.version=...". Read it with buildVersion, which covers builds
// that don't set it, such as go install.
var version = "dev"

// buildVersion is the version that --version and the MCP server report.
func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	return resolveVersion(version, info, ok)
}

// resolveVersion returns the stamped version if there is one. Otherwise it returns the main module's version from the
// Go build info, without its "v" (as stamped versions are), or "dev" when the build info has none.
func resolveVersion(stamped string, info *debug.BuildInfo, ok bool) string {
	if stamped != "" && stamped != "dev" {
		return stamped
	}
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "dev"
	}
	return strings.TrimPrefix(info.Main.Version, "v")
}

func main() {
	if err := rootCmd().Execute(); err != nil {
		// cobra has already printed the error.
		os.Exit(1)
	}
}

func rootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "paperless-ngx-mcp-code-mode",
		Short: "Code-mode MCP server for Paperless-ngx",
		Long: "paperless-ngx-mcp-code-mode is a code-mode MCP server for Paperless-ngx. " +
			"It exposes the entire REST API through three tools: search, describe and execute.",
	}
	cmd.Version = buildVersion()
	cmd.AddCommand(mcpCmd())
	return cmd
}

func mcpCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "mcp",
		Short: "Run the MCP server over stdio",
		Long: "Run the MCP server over stdio. It is configured through environment variables; " +
			"see the README. It fetches the schema, builds the operation model and TypeScript declarations or loads them from its cache, " +
			"then serves MCP on stdin and stdout until stdin closes or it gets a signal.",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		PreRunE:      loadConfig,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := configFrom(cmd.Context())
			if err != nil {
				return err
			}
			log := logger(cmd)

			// Signals cancel ctx, so they end the schema fetch, the cache
			// lock wait and the server alike. Go's default action for them
			// exits without running defers. SIGPIPE, raised when a response
			// is written after the client has gone, is ignored so that the
			// write fails with EPIPE instead. SIGHUP and SIGPIPE are never
			// raised on Windows.
			signal.Ignore(syscall.SIGPIPE)
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
			defer stop()
			// Until stop runs, NotifyContext swallows every signal after the
			// first; restoring the default action lets a second one end a
			// stalled shutdown.
			context.AfterFunc(ctx, stop)

			client := paperless.New(cfg.URL, cfg.Token, cfg.HTTPTimeout.D())
			doc, err := spec.Fetch(ctx, client)
			if err != nil {
				return err
			}
			log.Info("schema fetched", "url", cfg.URL.String(), "openapi", doc.OpenAPI,
				"api", doc.InfoVersion, "bytes", len(doc.Raw), "sha256", doc.SHA256)

			cache, err := spec.OpenCache(cfg.CacheDir.String(), cfg.URL.URL())
			if err != nil {
				log.Warn("caching is off", "err", err)
			}
			artifacts, out, err := spec.Process(ctx, cache, doc)
			if err != nil {
				return err
			}
			if out.Hit {
				log.Info("cache hit", "dir", cache.Dir())
			} else {
				log.Info("cache miss; rebuilt", "reason", out.Miss)
			}
			for _, w := range out.Warnings {
				log.Warn("schema normalized", "change", w)
			}
			if out.StoreErr != nil {
				log.Warn("cache write failed; the next start rebuilds", "err", out.StoreErr)
			}
			ids := make([]string, len(artifacts.Model.Operations))
			pops := make([]policy.Op, len(artifacts.Model.Operations))
			for i, op := range artifacts.Model.Operations {
				ids[i], pops[i] = op.ID, server.PolicyOp(op)
			}
			for _, id := range policy.MissingFromAllowList(ids) {
				log.Warn("the op.onlyReads allow-list names an operation the schema lacks", "operation", id)
			}
			if len(cfg.Policies.Policies()) == 0 {
				log.Warn("no call policies (PAPERLESS_MCP_POLICIES=NONE): execute can make any call, writes included")
			}
			for _, c := range cfg.Policies.Counts(pops) {
				log.Info("call policy", "name", c.Name, "blocked", c.Refuses, "maybe", c.MayRefuse, "allowed", c.Allows)
			}
			log.Info("spec ready", "operations", len(artifacts.Model.Operations),
				"schemas", len(artifacts.Model.Schemas), "dts_bytes", len(artifacts.DTS))

			start := time.Now()
			idx, err := search.Build(artifacts.Model)
			if err != nil {
				return err
			}
			defer idx.Close()
			log.Info("search index built", "documents", idx.Docs(), "took", time.Since(start).Round(time.Millisecond))

			downloads, err := files.OpenDownloads(cfg.DownloadDir.String())
			if err != nil {
				return err
			}
			defer func() {
				if err := downloads.Close(); err != nil {
					log.Warn("removing the temporary download directory failed", "dir", downloads.Dir(), "err", err)
				}
			}()
			log.Info("downloads ready", "dir", downloads.Dir())

			roots := make([]string, len(cfg.UploadDirs))
			for i, d := range cfg.UploadDirs {
				roots[i] = d.String()
				// The default temporary download directory may sit inside a
				// root, such as $TMPDIR; uploads refuse files inside it
				// anyway. One the user chose must not overlap.
				if cfg.DownloadDir != "" && files.Overlap(roots[i], downloads.Dir()) {
					return fmt.Errorf("PAPERLESS_MCP_DOWNLOAD_DIR (%s) overlaps the upload directory %s; "+
						"the download directory is never an upload root", downloads.Dir(), roots[i])
				}
			}
			uploads, err := files.OpenUploads(roots, downloads.Dir())
			if err != nil {
				return err
			}
			defer uploads.Close()
			if len(roots) == 0 {
				log.Info("uploads are disabled (PAPERLESS_MCP_UPLOAD_DIRS is unset)")
			} else {
				log.Info("uploads ready", "dirs", cfg.UploadDirs.String())
			}

			b, err := binding.New(artifacts.Model, client, binding.Options{Policies: cfg.Policies, Downloads: downloads, Uploads: uploads, Logger: log})
			if err != nil {
				return err
			}
			limits := sandbox.Limits{
				Timeout:        cfg.Exec.Timeout.D(),
				MaxCalls:       int(cfg.Exec.MaxCalls),
				ResultMaxBytes: int(cfg.Exec.ResultMaxBytes),
				LogMaxBytes:    int(cfg.Exec.LogMaxBytes),
			}
			rt, err := sandbox.New(b.Config(limits))
			if err != nil {
				return err
			}

			srv, err := server.New(server.Options{
				Artifacts: artifacts,
				Version:   buildVersion(),
				Policies:  cfg.Policies,
				Runtime:   rt,
				Limits:    limits,
				Logger:    log,
				Search:    idx.Search,
				Suggest:   idx.Suggest,
			})
			if err != nil {
				return err
			}
			stdio := mcpserver.NewStdioServer(srv)
			stdio.SetErrorLogger(slog.NewLogLogger(log.Handler(), slog.LevelError))
			log.Info("serving MCP on stdio", "policies", len(cfg.Policies.Policies()), "exec_timeout", limits.Timeout,
				"exec_max_calls", limits.MaxCalls, "exec_result_max_bytes", limits.ResultMaxBytes, "exec_log_max_bytes", limits.LogMaxBytes)
			err = stdio.Listen(ctx, cmd.InOrStdin(), cmd.OutOrStdout())
			if errors.Is(err, context.Canceled) && ctx.Err() != nil {
				// A signal cancelled ctx: shutting down on request succeeds.
				log.Info("stopped", "reason", context.Cause(ctx))
				return nil
			}
			return err
		},
	}
}

// logger logs to the command's stderr: stdout belongs to the MCP protocol.
func logger(cmd *cobra.Command) *slog.Logger {
	return slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), nil))
}

// configKey is the context key for the configuration loadConfig parsed.
type configKey struct{}

// loadConfig is the PreRunE of every command that needs the configuration.
// It parses the configuration from the environment, warns about unknown
// PAPERLESS_MCP_* variables, and stores the configuration in cmd's context
// for RunE to read with configFrom.
func loadConfig(cmd *cobra.Command, _ []string) error {
	cfg, err := env.ParseAs[config.Config]()
	if err != nil {
		return configError(err)
	}
	unknown, err := config.UnknownKeys(os.Environ())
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
