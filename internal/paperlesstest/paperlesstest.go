// Package paperlesstest runs a real paperless-ngx in a container for tests:
// the release image named by Image, with Redis beside it and the
// image's default SQLite database. Tests use it wherever a mock would have
// to guess how paperless behaves.
//
// It needs a Docker-compatible API that testcontainers-go can reach: Docker,
// Colima, Podman, or Apple's container through socktainer (see
// testdata/README.md). Without one, and under -short, Start skips the
// calling test.
package paperlesstest

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperless"
)

// Image is the paperless-ngx image the tests run. testdata/schema.json is
// generated from the same image: the Makefile reads this line, so keep it a
// single-line string constant.
const Image = "ghcr.io/paperless-ngx/paperless-ngx:3.6.3"

const (
	redisImage = "docker.io/library/redis:8"
	// Tika and Gotenberg, as in the pinned release's
	// docker/compose/docker-compose.postgres-tika.yml.
	tikaImage      = "docker.io/apache/tika:3.3.1.0"
	gotenbergImage = "docker.io/gotenberg/gotenberg:8.38"
	adminUser      = "admin"
	// Startup is about 10s once the image is pulled; the pull is the slow part.
	startupTimeout = 5 * time.Minute
	// A text document takes a second or two to consume; a PDF goes
	// through OCR and can take much longer.
	consumeTimeout = 3 * time.Minute
)

// Instance is a running paperless-ngx.
type Instance struct {
	// URL is the base URL, with no trailing slash.
	URL string
	// Token is an API token for a superuser.
	Token string

	cleanup []func(context.Context) error
}

// Start runs a fresh paperless-ngx for the test and returns it once it
// serves its API. The containers are removed when the test ends.
func Start(t *testing.T) *Instance {
	t.Helper()
	if testing.Short() {
		t.Skip("paperlesstest: -short skips tests that start a paperless-ngx container")
	}
	testcontainers.SkipIfProviderIsNotHealthy(t)
	in, err := Run(t.Context())
	if in != nil {
		t.Cleanup(func() { in.Close(context.Background()) })
	}
	if err != nil {
		t.Fatalf("paperlesstest: %v", err)
	}
	return in
}

// Option changes what Run starts.
type Option func(*options)

type options struct {
	tika bool
}

// WithTika also runs Apache Tika and Gotenberg, and points paperless at
// them, so it can consume email (.eml) and office documents. It adds two
// containers and their startup time.
func WithTika() Option {
	return func(o *options) { o.tika = true }
}

// Run starts a fresh paperless-ngx and returns it once it serves its API,
// for callers that aren't tests, such as the eval harness. Close removes
// its containers; on error, the returned Instance (if not nil) still needs
// closing.
func Run(ctx context.Context, opts ...Option) (*Instance, error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	in := &Instance{}
	nw, err := network.New(ctx)
	if nw != nil {
		in.cleanup = append(in.cleanup, func(ctx context.Context) error { return nw.Remove(ctx) })
	}
	if err != nil {
		return in, fmt.Errorf("creating network: %w", err)
	}

	redis, err := testcontainers.Run(ctx, redisImage,
		network.WithNetwork([]string{"redis"}, nw),
		testcontainers.WithWaitStrategy(wait.ForLog("Ready to accept connections")),
	)
	if redis != nil {
		in.cleanup = append(in.cleanup, func(ctx context.Context) error { return redis.Terminate(ctx) })
	}
	if err != nil {
		return in, fmt.Errorf("starting redis: %w", err)
	}

	password := rand.Text()
	env := map[string]string{
		"PAPERLESS_REDIS":          "redis://redis:6379",
		"PAPERLESS_SECRET_KEY":     rand.Text(),
		"PAPERLESS_ADMIN_USER":     adminUser,
		"PAPERLESS_ADMIN_PASSWORD": password,
	}
	if o.tika {
		if err := startTika(ctx, in, nw); err != nil {
			return in, err
		}
		env["PAPERLESS_TIKA_ENABLED"] = "1"
		env["PAPERLESS_TIKA_ENDPOINT"] = "http://tika:9998"
		env["PAPERLESS_TIKA_GOTENBERG_ENDPOINT"] = "http://gotenberg:3000"
	}
	ctr, err := testcontainers.Run(ctx, Image,
		network.WithNetwork([]string{"paperless"}, nw),
		testcontainers.WithExposedPorts("8000/tcp"),
		testcontainers.WithEnv(env),
		// The superuser exists before the webserver starts. Wait on the log,
		// not an HTTP probe: the probe goes through the mapped port, which
		// some runtimes don't forward (see endpoint). WithWaitStrategy would
		// cap the wait at testcontainers' 60s default.
		testcontainers.WithWaitStrategyAndDeadline(startupTimeout,
			wait.ForLog("Listening at:").WithStartupTimeout(startupTimeout),
		),
	)
	if ctr != nil {
		in.cleanup = append(in.cleanup, func(ctx context.Context) error { return ctr.Terminate(ctx) })
	}
	if err != nil {
		return in, fmt.Errorf("starting %s: %w", Image, err)
	}

	if in.URL, err = endpoint(ctx, ctr); err != nil {
		return in, err
	}
	if in.Token, err = fetchToken(ctx, in.URL, adminUser, password); err != nil {
		return in, err
	}
	return in, nil
}

// startTika runs Tika and Gotenberg on the network, as paperless's compose
// file does: Gotenberg converts email with JavaScript off and only local
// files allowed, so an email can't fetch anything.
func startTika(ctx context.Context, in *Instance, nw *testcontainers.DockerNetwork) error {
	tika, err := testcontainers.Run(ctx, tikaImage,
		network.WithNetwork([]string{"tika"}, nw),
		testcontainers.WithWaitStrategyAndDeadline(startupTimeout,
			wait.ForLog("Started Apache Tika server").WithStartupTimeout(startupTimeout)),
	)
	if tika != nil {
		in.cleanup = append(in.cleanup, func(ctx context.Context) error { return tika.Terminate(ctx) })
	}
	if err != nil {
		return fmt.Errorf("starting tika: %w", err)
	}
	gotenberg, err := testcontainers.Run(ctx, gotenbergImage,
		network.WithNetwork([]string{"gotenberg"}, nw),
		testcontainers.WithCmd("gotenberg", "--chromium-disable-javascript=true", "--chromium-allow-list=^file:///tmp/.*"),
		testcontainers.WithWaitStrategyAndDeadline(startupTimeout,
			wait.ForLog("server started").WithStartupTimeout(startupTimeout)),
	)
	if gotenberg != nil {
		in.cleanup = append(in.cleanup, func(ctx context.Context) error { return gotenberg.Terminate(ctx) })
	}
	if err != nil {
		return fmt.Errorf("starting gotenberg: %w", err)
	}
	return nil
}

// Close removes the instance's containers and network, newest first.
func (i *Instance) Close(ctx context.Context) error {
	var errs []error
	for _, c := range slices.Backward(i.cleanup) {
		errs = append(errs, c(ctx))
	}
	i.cleanup = nil
	return errors.Join(errs...)
}

// endpoint returns the base URL of the first of paperless's addresses that
// serves its API: the container's own IPs, then the mapped host port. Linux
// Docker and Apple's container reach container IPs from the host; Docker
// Desktop and Colima on macOS only reach the mapped port. Apple's container
// 1.5.0 (behind socktainer) accepts connections on mapped ports but forwards
// nothing, so a probe needs its own short timeout.
func endpoint(ctx context.Context, ctr *testcontainers.DockerContainer) (string, error) {
	var candidates []string
	ips, err := ctr.ContainerIPs(ctx)
	if err != nil {
		return "", fmt.Errorf("container IPs: %w", err)
	}
	for _, ip := range ips {
		candidates = append(candidates, "http://"+net.JoinHostPort(ip, "8000"))
	}
	mapped, err := ctr.PortEndpoint(ctx, "8000/tcp", "http")
	if err != nil {
		return "", fmt.Errorf("mapped port: %w", err)
	}
	candidates = append(candidates, mapped)

	probe := &http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(time.Minute)
	for {
		for _, base := range candidates {
			resp, err := probe.Get(base + "/api/schema/")
			if err != nil {
				continue
			}
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return base, nil
			}
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("paperless serves on none of %v", candidates)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// NewRequest builds a request for path (which starts with /api/) carrying
// the instance's token and the pinned Accept header.
func (i *Instance) NewRequest(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, i.URL+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Token "+i.Token)
	req.Header.Set("Accept", paperless.Accept)
	return req, nil
}

// UploadText uploads a text file as a document and waits until paperless
// has consumed it.
func (i *Instance) UploadText(t *testing.T, name, text string) {
	t.Helper()
	if _, err := i.Upload(t.Context(), name, "text/plain", []byte(text), nil); err != nil {
		t.Fatal(err)
	}
}

// Upload posts a file to post_document, with extra form fields (such as
// title, created, tags), waits until paperless has consumed it, and returns
// the new document's id.
func (i *Instance) Upload(ctx context.Context, name, contentType string, data []byte, fields map[string][]string) (int, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, vs := range fields {
		for _, v := range vs {
			if err := mw.WriteField(k, v); err != nil {
				return 0, err
			}
		}
	}
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", fmt.Sprintf("form-data; name=\"document\"; filename=%q", name))
	h.Set("Content-Type", contentType)
	part, err := mw.CreatePart(h)
	if err != nil {
		return 0, err
	}
	if _, err := part.Write(data); err != nil {
		return 0, err
	}
	if err := mw.Close(); err != nil {
		return 0, err
	}
	req, err := i.NewRequest(ctx, http.MethodPost, "/api/documents/post_document/", &body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	status, out, err := do(req)
	if err != nil {
		return 0, fmt.Errorf("upload %s: %w", name, err)
	}
	if status != http.StatusOK {
		return 0, fmt.Errorf("upload %s: %d %s", name, status, out)
	}
	var taskID string
	if err := json.Unmarshal(out, &taskID); err != nil {
		return 0, fmt.Errorf("upload %s: task id: %w (%s)", name, err, out)
	}
	return i.WaitTask(ctx, taskID)
}

// WaitTask polls a consumption task until it ends and returns the document
// it created. A failed task is an error carrying paperless's result.
func (i *Instance) WaitTask(ctx context.Context, taskID string) (int, error) {
	deadline := time.Now().Add(consumeTimeout)
	for time.Now().Before(deadline) {
		req, err := i.NewRequest(ctx, http.MethodGet, "/api/tasks/?task_id="+url.QueryEscape(taskID), nil)
		if err != nil {
			return 0, err
		}
		status, out, err := do(req)
		if err != nil {
			return 0, err
		}
		if status != http.StatusOK {
			return 0, fmt.Errorf("task %s: %d %s", taskID, status, out)
		}
		type task struct {
			Status             string `json:"status"`
			Result             string `json:"result"`
			RelatedDocument    any    `json:"related_document"`
			RelatedDocumentIDs []int  `json:"related_document_ids"`
		}
		// The list is a plain array in older releases and paginated in
		// 3.5.1.
		var tasks []task
		if err := json.Unmarshal(out, &tasks); err != nil {
			var page struct {
				Results []task `json:"results"`
			}
			if err := json.Unmarshal(out, &page); err != nil {
				return 0, fmt.Errorf("task %s: %w", taskID, err)
			}
			tasks = page.Results
		}
		if len(tasks) == 1 {
			// 3.5.1 reports status in lower case and the document in
			// related_document_ids; older releases used SUCCESS and
			// related_document.
			switch strings.ToUpper(tasks[0].Status) {
			case "SUCCESS":
				if len(tasks[0].RelatedDocumentIDs) > 0 {
					return tasks[0].RelatedDocumentIDs[0], nil
				}
				switch v := tasks[0].RelatedDocument.(type) {
				case float64:
					return int(v), nil
				case string:
					if n, err := strconv.Atoi(v); err == nil {
						return n, nil
					}
				}
				return 0, fmt.Errorf("task %s succeeded without a document: %s", taskID, tasks[0].Result)
			case "FAILURE", "REVOKED":
				return 0, fmt.Errorf("task %s failed: %s", taskID, tasks[0].Result)
			}
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return 0, fmt.Errorf("task %s: paperless didn't consume the upload in time", taskID)
}

func do(req *http.Request) (int, []byte, error) {
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	return resp.StatusCode, out, err
}

// fetchToken exchanges a username and password for an API token.
func fetchToken(ctx context.Context, base, user, password string) (string, error) {
	creds, err := json.Marshal(map[string]string{"username": user, "password": password})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/token/", bytes.NewReader(creds))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("requesting token: %w", err)
	}
	defer resp.Body.Close()
	var out struct {
		Token string `json:"token"`
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("requesting token: %s", resp.Status)
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.Token == "" {
		return "", fmt.Errorf("requesting token: no token in response (%v)", err)
	}
	return out.Token, nil
}
