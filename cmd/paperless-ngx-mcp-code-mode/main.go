// Command paperless-ngx-mcp-code-mode is a code-mode MCP server for
// Paperless-ngx. It exposes the whole REST API through three tools: search,
// describe and execute. See docs/PRD.md.
package main

import (
	"io"
	"os"

	"github.com/spf13/cobra"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes the CLI with args and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	cmd := rootCmd()
	cmd.SetArgs(args)
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	if err := cmd.Execute(); err != nil {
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
	return cmd
}
