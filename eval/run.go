package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperlesstest"
)

// Record is one line of runs.jsonl: one task, run once by one agent
// against one server.
type Record struct {
	ID          string    `json:"id"`
	Task        string    `json:"task"`
	Tags        []string  `json:"tags"`
	Agent       string    `json:"agent"`
	Model       string    `json:"model,omitempty"`
	Server      string    `json:"server"`
	Repeat      int       `json:"repeat"`
	Pass        bool      `json:"pass"`
	Reasons     []string  `json:"reasons,omitempty"`
	Error       string    `json:"error,omitempty"`
	Answer      string    `json:"answer,omitempty"`
	Metrics     Metrics   `json:"metrics"`
	ToolDefs    *ToolDefs `json:"tool_defs,omitempty"`
	SeedVersion int       `json:"seed_version"`
	Started     time.Time `json:"started"`
}

// job is one cell of the matrix.
type job struct {
	task   *Task
	agent  Agent
	server *builtServer
	repeat int
}

func (j job) id() string {
	return fmt.Sprintf("%s.%s.%s.%d", j.task.Name, j.agent.Name, j.server.Name, j.repeat)
}

// builtServer is a Server after its build step, with the variables its
// templates expand with.
type builtServer struct {
	Server
	vars Vars
}

// buildServers runs each server's build once, in order.
func buildServers(ctx context.Context, servers []Server, root, binDir string) ([]*builtServer, error) {
	var out []*builtServer
	for _, s := range servers {
		b := &builtServer{Server: s, vars: Vars{Root: root, BinDir: binDir}}
		dir := root
		if s.Repo != "" {
			src, err := os.MkdirTemp("", "eval-src-"+s.Name+"-")
			if err != nil {
				return nil, err
			}
			repo := s.Repo
			if !filepath.IsAbs(repo) {
				repo = filepath.Join(root, repo)
			}
			// git archive exports the ref without touching the repo's
			// working tree.
			archive := fmt.Sprintf("git -C %s archive --format=tar %s | tar -x -C %s",
				shellQuote(repo), shellQuote(s.Ref), shellQuote(src))
			if out, err := exec.CommandContext(ctx, "sh", "-c", archive).CombinedOutput(); err != nil {
				return nil, fmt.Errorf("server %s: exporting %s at %s: %v: %s", s.Name, repo, s.Ref, err, out)
			}
			b.vars.SrcDir, dir = src, src
		}
		if len(s.Build) > 0 {
			argv, err := expandAll(s.Build, b.vars)
			if err != nil {
				return nil, fmt.Errorf("server %s: build: %w", s.Name, err)
			}
			cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
			cmd.Dir = dir
			cmd.Env = append(agentEnv(), "CGO_ENABLED=0")
			if out, err := cmd.CombinedOutput(); err != nil {
				return nil, fmt.Errorf("server %s: build %v: %v: %s", s.Name, argv, err, out)
			}
		}
		out = append(out, b)
	}
	return out, nil
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// harness holds what every run shares.
type harness struct {
	seed      *Seed
	seedFiles map[string]any
	outDir    string // the results directory
	keep      bool   // keep each run's working directory

	mu      sync.Mutex
	records *os.File
}

// runJob runs one cell: a fresh paperless, the seed, the agent, the checks.
func (h *harness) runJob(ctx context.Context, j job) Record {
	rec := Record{
		ID: j.id(), Task: j.task.Name, Tags: j.task.Tags,
		Agent: j.agent.Name, Model: j.agent.Model, Server: j.server.Name, Repeat: j.repeat,
		SeedVersion: h.seed.Version, Started: time.Now().UTC(),
	}
	fail := func(format string, args ...any) Record {
		rec.Error = fmt.Sprintf(format, args...)
		return rec
	}

	seed, err := j.task.seed(h.seed)
	if err != nil {
		return fail("%v", err)
	}
	var opts []paperlesstest.Option
	if slices.Contains(j.task.Services, "tika") {
		opts = append(opts, paperlesstest.WithTika())
	}
	in, err := paperlesstest.Run(ctx, opts...)
	if in != nil {
		defer in.Close(context.WithoutCancel(ctx))
	}
	if err != nil {
		return fail("paperless: %v", err)
	}
	if err := seed.Apply(ctx, in); err != nil {
		return fail("seed: %v", err)
	}

	work, err := os.MkdirTemp("", "eval-run-")
	if err != nil {
		return fail("%v", err)
	}
	if !h.keep {
		defer os.RemoveAll(work)
	}
	vars := j.server.vars
	vars.UploadDir = filepath.Join(work, "uploads")
	vars.DownloadDir = filepath.Join(work, "downloads")
	agentDir := filepath.Join(work, "agent")
	for _, d := range []string{vars.UploadDir, vars.DownloadDir, agentDir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return fail("%v", err)
		}
	}
	files := h.seedFiles
	if j.task.Overlay != nil {
		if files, err = seed.Files(); err != nil {
			return fail("seed files: %v", err)
		}
	}
	files = maps.Clone(files)
	if j.task.HasFiles {
		if err := os.CopyFS(vars.UploadDir, os.DirFS(filepath.Join(j.task.Dir, "files"))); err != nil {
			return fail("task files: %v", err)
		}
		if err := addFiles(files, vars.UploadDir); err != nil {
			return fail("task files: %v", err)
		}
	}

	prompt, err := expand(j.task.Prompt, vars)
	if err != nil {
		return fail("prompt: %v", err)
	}
	command, err := expandAll(j.server.Command, vars)
	if err != nil {
		return fail("server command: %v", err)
	}
	env := map[string]string{"PAPERLESS_URL": in.URL, "PAPERLESS_TOKEN": in.Token}
	extra := maps.Clone(j.server.Env)
	if extra == nil {
		extra = map[string]string{}
	}
	if j.task.Writes {
		maps.Copy(extra, j.server.WriteEnv)
	}
	for _, tag := range j.task.Tags {
		maps.Copy(extra, j.server.TagEnv[tag])
	}
	for k, v := range extra {
		if env[k], err = expand(v, vars); err != nil {
			return fail("server env %s: %v", k, err)
		}
	}

	// The definitions' cost, measured on the same instance and environment.
	envList := agentEnv()
	for k, v := range env {
		envList = append(envList, k+"="+v)
	}
	if rec.ToolDefs, err = measureToolDefs(ctx, command, envList, agentDir); err != nil {
		return fail("measuring tool definitions: %v", err)
	}

	transcript, err := os.Create(filepath.Join(h.outDir, "transcripts", rec.ID+".jsonl"))
	if err != nil {
		return fail("%v", err)
	}
	defer transcript.Close()
	actx, cancel := context.WithTimeout(ctx, time.Duration(j.task.Timeout))
	defer cancel()
	out := runAgent(actx, AgentRun{
		Agent: j.agent, Prompt: prompt, WorkDir: agentDir,
		Command: command, Env: env, MaxTurns: j.task.MaxTurns,
		Transcript: transcript,
	})
	rec.Answer, rec.Metrics, rec.Error = out.Answer, out.Metrics, out.Error
	if out.Metrics.OtherToolCalls > 0 {
		rec.Reasons = append(rec.Reasons, fmt.Sprintf("the agent used %d tools outside the MCP server", out.Metrics.OtherToolCalls))
	}

	// An upload or bulk edit the agent started may still be running; check
	// the state it leaves, not a moment in the middle.
	if err := waitIdle(ctx, in); err != nil {
		return fail("waiting for paperless's tasks: %v", err)
	}
	vals := map[string]any{"answer": out.Answer, "files": files}
	if vals["downloads"], err = listDownloads(vars.DownloadDir); err != nil {
		return fail("downloads: %v", err)
	}
	for name, path := range j.task.Queries {
		b, err := send(ctx, in, http.MethodGet, path, nil)
		if err != nil {
			return fail("query %s: %v", name, err)
		}
		if vals[name], err = decodeJSON(b); err != nil {
			return fail("query %s: %v", name, err)
		}
	}
	rec.Reasons = append(rec.Reasons, runChecks(j.task.Checks, vals)...)
	rec.Pass = rec.Error == "" && len(rec.Reasons) == 0
	return rec
}

// waitIdle waits until paperless has no pending or running task.
func waitIdle(ctx context.Context, in *paperlesstest.Instance) error {
	deadline := time.Now().Add(3 * time.Minute)
	for {
		b, err := send(ctx, in, http.MethodGet, "/api/tasks/?page_size=1000", nil)
		if err != nil {
			return err
		}
		v, err := decodeJSON(b)
		if err != nil {
			return err
		}
		// A plain list in older releases, paginated in 3.5.1.
		list, ok := v.([]any)
		if !ok {
			m, _ := v.(map[string]any)
			list, _ = m["results"].([]any)
		}
		busy := false
		for _, t := range list {
			s, _ := t.(map[string]any)["status"].(string)
			switch strings.ToUpper(s) {
			case "PENDING", "STARTED", "RETRY", "RECEIVED":
				busy = true
			}
		}
		if !busy {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("tasks still running after 3 minutes")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// listDownloads lists every file under dir, with name relative to it.
func listDownloads(dir string) ([]any, error) {
	out := []any{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := fileInfo(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		info["name"] = filepath.ToSlash(rel)
		out = append(out, info)
		return nil
	})
	return out, err
}

func addFiles(files map[string]any, dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := fileInfo(filepath.Join(dir, e.Name()))
		if err != nil {
			return err
		}
		files[e.Name()] = info
	}
	return nil
}

func (h *harness) write(r Record) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	_, err = h.records.Write(append(b, '\n'))
	return err
}
