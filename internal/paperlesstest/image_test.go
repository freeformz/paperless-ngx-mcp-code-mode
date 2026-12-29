//go:build unix && mcpimage

package paperlesstest_test

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/client/transport"
	"github.com/mark3labs/mcp-go/mcp"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperlesstest"
)

// TestMCPImage smoke-tests built container images of the server against a real paperless-ngx. The mcpimage build tag
// keeps it out of ordinary test runs; .github/workflows/images.yml runs it:
//
//	go test -tags=mcpimage ./internal/paperlesstest -run '^TestMCPImage$' -mcp-images=linux/amd64=smoke:amd64
var (
	mcpImages  = flag.String("mcp-images", "", "comma-separated platform=image pairs for TestMCPImage; required")
	mcpVersion = flag.String("mcp-version", "", "the version the images must report; empty accepts any")
	mcpHost    = flag.String("mcp-host", "", "this machine's address as containers see it; empty uses Docker's host-gateway")
)

const (
	serverName = "paperless-ngx-mcp-code-mode"
	// imageUser is the image's user and group.
	imageUser = 65532
	// Starting a container and one tool call, under emulation at worst.
	imageTimeout = 3 * time.Minute
)

func TestMCPImage(t *testing.T) {
	if *mcpImages == "" {
		t.Fatal("no -mcp-images")
	}
	// Run, not Start: a missing container runtime is a failure here, not a skip.
	p, err := paperlesstest.Run(t.Context())
	if p != nil {
		t.Cleanup(func() {
			if err := p.Close(context.Background()); err != nil {
				t.Error(err)
			}
		})
	}
	if err != nil {
		t.Fatal(err)
	}
	original := []byte("A synthetic document for the image smoke test.\n")
	docID, err := p.Upload(t.Context(), "smoke.txt", "text/plain", original, nil)
	if err != nil {
		t.Fatal(err)
	}
	serverArgs := forward(t, p)
	download := fmt.Sprintf("return await api.documents_download_retrieve({id: %d, original: true})", docID)

	for _, pair := range strings.Split(*mcpImages, ",") {
		platform, image, ok := strings.Cut(pair, "=")
		if !ok {
			t.Fatalf("-mcp-images: %q isn't platform=image", pair)
		}
		t.Run(platform, func(t *testing.T) {
			name := fmt.Sprintf("mcp-smoke-%d-%s", os.Getpid(), path.Base(platform))
			run := func(t *testing.T, container string, args ...string) *client.Client {
				t.Helper()
				all := slices.Concat([]string{"run", "-i", "--name", container, "--platform", platform}, serverArgs, args, []string{image})
				return connect(t, p.Token, container, all)
			}

			t.Run("image", func(t *testing.T) {
				if got := docker(t, "image", "inspect", "--format", "{{.Config.User}}", image); got != fmt.Sprintf("%d:%d", imageUser, imageUser) {
					t.Errorf("user = %q", got)
				}
				version := docker(t, "run", "--rm", "--platform", platform, image, "--version")
				got, ok := strings.CutPrefix(version, serverName+" version ")
				if !ok || got == "" || *mcpVersion != "" && got != *mcpVersion {
					t.Errorf("--version = %q, want version %q", version, *mcpVersion)
				}
				container := name + "-files"
				docker(t, "create", "--name", container, "--platform", platform, image)
				t.Cleanup(func() { remove(t, container) })
				files := export(t, container)
				for _, f := range []string{
					"usr/local/bin/" + serverName,
					"usr/share/doc/" + serverName + "/LICENSE",
					"usr/share/doc/" + serverName + "/THIRD_PARTY_NOTICES.txt",
					"etc/ssl/certs/ca-certificates.crt",
					"tmp",
				} {
					if files[f] == nil {
						t.Errorf("the image lacks /%s", f)
					}
				}
				if h := files["cache"]; h == nil || h.Uid != imageUser || h.Mode&0o777 != 0o700 {
					t.Errorf("/cache = %+v, want mode 0700 owned by %d", h, imageUser)
				}
			})

			t.Run("defaults", func(t *testing.T) {
				container := name + "-defaults"
				c := run(t, container)
				if text, failed := execute(t, c, `return await api.tags_create({}, {name: "refused"})`); !failed || !strings.Contains(text, "RefusedError") {
					t.Errorf("a write by default: %s", text)
				}
				if n := count(t, p, "/api/tags/"); n != 0 {
					t.Errorf("tags after a refused write = %d", n)
				}
				got := result[struct{ Path string }](t, c, download)
				if !strings.HasPrefix(got.Path, "/tmp/") {
					t.Errorf("download path = %q, want one under /tmp", got.Path)
				}
				log := disconnect(t, c, container)
				for _, problem := range []string{"caching is off", "cache write failed"} {
					if strings.Contains(log, problem) {
						t.Errorf("the cache isn't writable:\n%s", log)
					}
				}
				if !strings.Contains(log, "serving MCP on stdio") {
					t.Errorf("unexpected log:\n%s", log)
				}
				// The temporary download directory is gone once the server has stopped.
				for f := range export(t, container) {
					if strings.HasPrefix(f, "tmp/") {
						t.Errorf("left behind: /%s", f)
					}
				}
			})

			t.Run("mounts", func(t *testing.T) {
				downloads, uploads := tempDir(t, 0o700), tempDir(t, 0o755)
				text := []byte("A synthetic upload from " + platform + ".\n")
				writeFile(t, filepath.Join(uploads, "up.txt"), text, 0o644)
				mounts := name + "-mounts"
				c := run(t, mounts,
					"--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()),
					"-v", downloads+":/downloads", "-e", "PAPERLESS_MCP_DOWNLOAD_DIR=/downloads",
					"-v", uploads+":/uploads:ro", "-e", "PAPERLESS_MCP_UPLOAD_DIRS=/uploads",
					"-e", `PAPERLESS_MCP_POLICIES=uploads|op.onlyReads || op.operationId == "documents_post_document_create"`)

				got := result[struct{ Path string }](t, c, download)
				rel, ok := strings.CutPrefix(got.Path, "/downloads/")
				if !ok {
					t.Fatalf("download path = %q, want one under /downloads", got.Path)
				}
				file := filepath.Join(downloads, rel)
				if b, err := os.ReadFile(file); err != nil || !bytes.Equal(b, original) {
					t.Errorf("downloaded %q, %v", b, err)
				}
				checkOwned(t, file, 0o600)
				checkOwned(t, filepath.Dir(file), fs.ModeDir|0o700)

				task := result[string](t, c, `return await api.documents_post_document_create({}, {document: "/uploads/up.txt"})`)
				if _, err := p.WaitTask(t.Context(), task); err != nil {
					t.Error(err)
				}
				disconnect(t, c, mounts)
			})

			// What the documentation says of the image's own user. Only Linux enforces a bind mount's permissions on the
			// container's user; Docker Desktop and Apple's container map them.
			if runtime.GOOS != "linux" {
				return
			}
			t.Run("image user permissions", func(t *testing.T) {
				downloads, uploads := tempDir(t, 0o700), tempDir(t, 0o755)
				writeFile(t, filepath.Join(uploads, "private.txt"), []byte("private\n"), 0o600)
				user := name + "-user"
				c := run(t, user,
					"-v", downloads+":/downloads", "-e", "PAPERLESS_MCP_DOWNLOAD_DIR=/downloads",
					"-v", uploads+":/uploads:ro", "-e", "PAPERLESS_MCP_UPLOAD_DIRS=/uploads",
					"-e", "PAPERLESS_MCP_POLICIES=NONE")
				if text, failed := execute(t, c, download); !failed || !strings.Contains(text, "permission denied") {
					t.Errorf("download into another user's 0700 directory: %s", text)
				}
				text, failed := execute(t, c, `return await api.documents_post_document_create({}, {document: "/uploads/private.txt"})`)
				if !failed || !strings.Contains(text, "can't be read") {
					t.Errorf("upload of another user's 0600 file: %s", text)
				}
				disconnect(t, c, user)
			})
		})
	}
}

// forward serves p on every address of this machine, since a container can't reach paperless's own address on every
// runtime, and returns the docker run arguments that point the server there. The token is passed by name only.
func forward(t *testing.T, p *paperlesstest.Instance) []string {
	t.Helper()
	target, err := url.Parse(p.URL)
	if err != nil {
		t.Fatal(err)
	}
	var listen net.ListenConfig
	l, err := listen.Listen(t.Context(), "tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(httputil.NewSingleHostReverseProxy(target))
	_ = srv.Listener.Close()
	srv.Listener = l
	srv.Start()
	t.Cleanup(srv.Close)

	_, port, err := net.SplitHostPort(l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	host, args := *mcpHost, []string{}
	if host == "" {
		host, args = "host.docker.internal", []string{"--add-host", "host.docker.internal:host-gateway"}
	}
	return append(args, "-e", "PAPERLESS_URL=http://"+net.JoinHostPort(host, port), "-e", "PAPERLESS_TOKEN")
}

// connect starts the server with docker args and initializes an MCP session with it.
func connect(t *testing.T, token, container string, args []string) *client.Client {
	t.Helper()
	// mcp-go closes its stderr pipe before waiting for docker run. A final log line can then kill the Docker CLI
	// with SIGPIPE. Let os/exec drain stderr through Wait instead; disconnect reads the logs from the container.
	cmd := transport.WithCommandFunc(func(ctx context.Context, name string, env, args []string) (*exec.Cmd, error) {
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Env = append(os.Environ(), env...)
		cmd.Stderr = io.Discard
		return cmd, nil
	})
	c, err := client.NewStdioMCPClientWithOptions("docker", []string{"PAPERLESS_TOKEN=" + token}, args, cmd)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		remove(t, container)
		_ = c.Close()
	})

	ctx, cancel := context.WithTimeout(t.Context(), imageTimeout)
	defer cancel()
	var req mcp.InitializeRequest
	req.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	req.Params.ClientInfo = mcp.Implementation{Name: "image-smoke", Version: "0"}
	init, err := c.Initialize(ctx, req)
	if err != nil {
		t.Fatalf("initialize: %v\n%s", err, docker(t, "logs", container))
	}
	if *mcpVersion != "" && init.ServerInfo.Version != *mcpVersion {
		t.Errorf("serverInfo.version = %q, want %q", init.ServerInfo.Version, *mcpVersion)
	}
	tools, err := c.ListTools(ctx, mcp.ListToolsRequest{})
	if err != nil {
		t.Fatalf("tools/list: %v", err)
	}
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"describe", "execute", "search"}) {
		t.Errorf("tools = %v", names)
	}
	return c
}

// disconnect closes the server's stdin, fails t unless it exits 0, and returns its log.
func disconnect(t *testing.T, c *client.Client, container string) string {
	t.Helper()
	if err := c.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
		t.Errorf("the server didn't stop cleanly: %v", err)
	}
	out, err := exec.CommandContext(t.Context(), "docker", "logs", container).CombinedOutput()
	if err != nil {
		t.Fatalf("docker logs: %v: %s", err, out)
	}
	return string(out)
}

// execute runs code and returns the tool's text and whether it failed.
func execute(t *testing.T, c *client.Client, code string) (string, bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), imageTimeout)
	defer cancel()
	var req mcp.CallToolRequest
	req.Params.Name = "execute"
	req.Params.Arguments = map[string]any{"code": code}
	res, err := c.CallTool(ctx, req)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	var text strings.Builder
	for _, content := range res.Content {
		if tc, ok := content.(mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	return text.String(), res.IsError
}

// result runs code, which must succeed, and decodes what it returns.
func result[T any](t *testing.T, c *client.Client, code string) T {
	t.Helper()
	text, failed := execute(t, c, code)
	var out struct{ Result T }
	if failed {
		t.Fatalf("execute %s: %s", code, text)
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("execute %s: %v: %s", code, err, text)
	}
	return out.Result
}

// count is the count of a paginated list.
func count(t *testing.T, p *paperlesstest.Instance, path string) int {
	t.Helper()
	req, err := p.NewRequest(t.Context(), http.MethodGet, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var page struct{ Count *int }
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil || page.Count == nil {
		t.Fatalf("GET %s: %s: no count (%v)", path, resp.Status, err)
	}
	return *page.Count
}

// docker runs a docker command and returns its trimmed standard output.
func docker(t *testing.T, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), imageTimeout)
	defer cancel()
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("docker %s: %v: %s", strings.Join(args, " "), err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

// remove removes a container.
func remove(t *testing.T, container string) {
	t.Helper()
	docker(t, "rm", "-f", container)
}

// export lists a container's files by their path without a leading slash.
func export(t *testing.T, container string) map[string]*tar.Header {
	t.Helper()
	archive := filepath.Join(t.TempDir(), "image.tar")
	docker(t, "export", "-o", archive, container)
	f, err := os.Open(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	files := map[string]*tar.Header{}
	for r := tar.NewReader(f); ; {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			return files
		}
		if err != nil {
			t.Fatal(err)
		}
		files[strings.Trim(strings.TrimPrefix(h.Name, "./"), "/")] = h
	}
}

// tempDir is a temporary directory with the given permissions.
func tempDir(t *testing.T, mode fs.FileMode) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, mode); err != nil {
		t.Fatal(err)
	}
	return dir
}

// writeFile writes a file with exactly the given permissions, whatever the umask.
func writeFile(t *testing.T, name string, data []byte, mode fs.FileMode) {
	t.Helper()
	if err := os.WriteFile(name, data, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(name, mode); err != nil {
		t.Fatal(err)
	}
}

// checkOwned fails t unless name has the given mode and belongs to this user.
func checkOwned(t *testing.T, name string, mode fs.FileMode) {
	t.Helper()
	info, err := os.Stat(name)
	if err != nil {
		t.Error(err)
		return
	}
	if info.Mode() != mode {
		t.Errorf("%s: mode %v, want %v", name, info.Mode(), mode)
	}
	if st, ok := info.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != os.Getuid() {
		t.Errorf("%s: not owned by uid %d", name, os.Getuid())
	}
}
