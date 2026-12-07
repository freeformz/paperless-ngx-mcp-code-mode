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
	"fmt"
	"io"
	"net"
	"net/http"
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
const Image = "ghcr.io/paperless-ngx/paperless-ngx:3.5.1"

const (
	redisImage = "docker.io/library/redis:8"
	adminUser  = "admin"
	// Startup is about 10s once the image is pulled; the pull is the slow part.
	startupTimeout = 5 * time.Minute
)

// Instance is a running paperless-ngx.
type Instance struct {
	// URL is the base URL, with no trailing slash.
	URL string
	// Token is an API token for a superuser.
	Token string
}

// Start runs a fresh paperless-ngx for the test and returns it once it
// serves its API. The containers are removed when the test ends.
func Start(t *testing.T) *Instance {
	t.Helper()
	if testing.Short() {
		t.Skip("paperlesstest: -short skips tests that start a paperless-ngx container")
	}
	testcontainers.SkipIfProviderIsNotHealthy(t)
	ctx := t.Context()

	nw, err := network.New(ctx)
	testcontainers.CleanupNetwork(t, nw)
	if err != nil {
		t.Fatalf("paperlesstest: creating network: %v", err)
	}

	redis, err := testcontainers.Run(ctx, redisImage,
		network.WithNetwork([]string{"redis"}, nw),
		testcontainers.WithWaitStrategy(wait.ForLog("Ready to accept connections")),
	)
	testcontainers.CleanupContainer(t, redis)
	if err != nil {
		t.Fatalf("paperlesstest: starting redis: %v", err)
	}

	password := rand.Text()
	ctr, err := testcontainers.Run(ctx, Image,
		network.WithNetwork([]string{"paperless"}, nw),
		testcontainers.WithExposedPorts("8000/tcp"),
		testcontainers.WithEnv(map[string]string{
			"PAPERLESS_REDIS":          "redis://redis:6379",
			"PAPERLESS_SECRET_KEY":     rand.Text(),
			"PAPERLESS_ADMIN_USER":     adminUser,
			"PAPERLESS_ADMIN_PASSWORD": password,
		}),
		// The superuser exists before the webserver starts. Wait on the log,
		// not an HTTP probe: the probe goes through the mapped port, which
		// some runtimes don't forward (see endpoint). WithWaitStrategy would
		// cap the wait at testcontainers' 60s default.
		testcontainers.WithWaitStrategyAndDeadline(startupTimeout,
			wait.ForLog("Listening at:").WithStartupTimeout(startupTimeout),
		),
	)
	testcontainers.CleanupContainer(t, ctr)
	if err != nil {
		t.Fatalf("paperlesstest: starting %s: %v", Image, err)
	}

	base, err := endpoint(ctx, ctr)
	if err != nil {
		t.Fatalf("paperlesstest: %v", err)
	}
	token, err := fetchToken(ctx, base, adminUser, password)
	if err != nil {
		t.Fatalf("paperlesstest: %v", err)
	}
	return &Instance{URL: base, Token: token}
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
	var body bytes.Buffer
	fmt.Fprintf(&body, "--b\r\nContent-Disposition: form-data; name=\"document\"; filename=%q\r\n"+
		"Content-Type: text/plain\r\n\r\n%s\r\n--b--\r\n", name, text)
	req, err := i.NewRequest(t.Context(), http.MethodPost, "/api/documents/post_document/", &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "multipart/form-data; boundary=b")
	if status, out := send(t, req); status != http.StatusOK {
		t.Fatalf("upload: %d %s", status, out)
	}
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		req, err := i.NewRequest(t.Context(), http.MethodGet, "/api/documents/?fields=id", nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, out := send(t, req); !strings.Contains(out, `"count":0`) {
			return
		}
		time.Sleep(time.Second)
	}
	t.Fatal("paperless didn't consume the upload in time")
}

func send(t *testing.T, req *http.Request) (int, string) {
	t.Helper()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(out)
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
