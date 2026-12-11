// Command eval runs a task suite against MCP servers with real agents and
// scores each run by checking paperless-ngx's state afterwards. See
// eval/README.md.
//
//	go run ./eval [flags]
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	tclog "github.com/testcontainers/testcontainers-go/log"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "eval:", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		configPath = flag.String("config", "eval/config.yaml", "agents and servers")
		tasksDir   = flag.String("tasks-dir", "eval/tasks", "task directories")
		seedDir    = flag.String("seed", "eval/seed", "the seed directory")
		outRoot    = flag.String("out", "eval/results", "where each eval run's results directory is created")
		tasks      = flag.String("tasks", "", "comma-separated task names (default: all)")
		tags       = flag.String("tags", "", "comma-separated tags: only tasks with one of them")
		agents     = flag.String("agents", "", "comma-separated agent names (default: all)")
		servers    = flag.String("servers", "", "comma-separated server names (default: all)")
		repeat     = flag.Int("repeat", 3, "runs per (task, agent, server)")
		parallel   = flag.Int("parallel", 2, "runs at once, each with its own paperless-ngx")
		baseline   = flag.String("baseline", "", "an earlier results directory to compare against")
		list       = flag.Bool("list", false, "print the runs that would happen, and exit")
		keep       = flag.Bool("keep", false, "keep each run's working directory (uploads, downloads)")
		resummary  = flag.String("summary", "", "rewrite summary.md of an existing results directory, and exit")
		verbose    = flag.Bool("v", false, "show testcontainers' logs")
	)
	flag.Parse()
	if !*verbose {
		tclog.SetDefault(tclog.NewNoopLogger())
	}
	if *repeat < 1 || *parallel < 1 {
		return fmt.Errorf("-repeat and -parallel must be at least 1")
	}

	var base []Record
	if *baseline != "" {
		var err error
		if base, err = readRecords(filepath.Join(*baseline, "runs.jsonl")); err != nil {
			return fmt.Errorf("-baseline: %w", err)
		}
	}
	if *resummary != "" {
		return rewriteSummary(*resummary, base)
	}

	cfg, err := LoadConfig(*configPath)
	if err != nil {
		return err
	}
	if err := cfg.selectNames(*agents, *servers); err != nil {
		return err
	}
	if err := cfg.resolveProfiles(); err != nil {
		return err
	}
	all, err := LoadTasks(*tasksDir)
	if err != nil {
		return err
	}
	selected, err := selectTasks(all, *tasks, *tags)
	if err != nil {
		return err
	}
	seed, err := LoadSeed(*seedDir)
	if err != nil {
		return err
	}
	for _, t := range selected {
		if _, err := t.seed(seed); err != nil {
			return err
		}
	}
	if *list {
		for _, t := range selected {
			for _, a := range cfg.Agents {
				for _, s := range cfg.Servers {
					for i := range *repeat {
						fmt.Printf("%s.%s.%s.%d\n", t.Name, a.Name, s.Name, i+1)
					}
				}
			}
		}
		return nil
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	sha := strings.TrimSpace(gitOutput(root, "describe", "--always", "--dirty"))
	outDir := filepath.Join(*outRoot, time.Now().UTC().Format("20060102T150405Z")+"-"+sha)
	if err := os.MkdirAll(filepath.Join(outDir, "transcripts"), 0o755); err != nil {
		return err
	}
	binDir, err := os.MkdirTemp("", "eval-bin-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(binDir)
	slog.Info("building servers", "servers", len(cfg.Servers))
	built, err := buildServers(ctx, cfg.Servers, root, binDir)
	if err != nil {
		return err
	}
	seedFiles, err := seed.Files()
	if err != nil {
		return err
	}
	records, err := os.Create(filepath.Join(outDir, "runs.jsonl"))
	if err != nil {
		return err
	}
	defer records.Close()
	h := &harness{seed: seed, seedFiles: seedFiles, outDir: outDir, keep: *keep, records: records}

	var jobs []job
	for _, t := range selected {
		for _, a := range cfg.Agents {
			for _, s := range built {
				for i := range *repeat {
					jobs = append(jobs, job{task: t, agent: a, server: s, repeat: i + 1})
				}
			}
		}
	}
	slog.Info("running", "runs", len(jobs), "parallel", *parallel, "results", outDir)
	queue := make(chan job)
	var wg sync.WaitGroup
	var mu sync.Mutex
	done, passed := 0, 0
	for range *parallel {
		wg.Go(func() {
			for j := range queue {
				rec := h.runJob(ctx, j)
				if err := h.write(rec); err != nil {
					slog.Error("writing record", "run", rec.ID, "err", err)
				}
				mu.Lock()
				done++
				if rec.Pass {
					passed++
				}
				slog.Info("run", "id", rec.ID, "pass", rec.Pass, "done", fmt.Sprintf("%d/%d", done, len(jobs)),
					"error", rec.Error, "reasons", strings.Join(rec.Reasons, "; "))
				mu.Unlock()
			}
		})
	}
	for _, j := range jobs {
		if ctx.Err() != nil {
			break
		}
		queue <- j
	}
	close(queue)
	wg.Wait()
	if err := rewriteSummary(outDir, base); err != nil {
		return err
	}
	slog.Info("finished", "passed", fmt.Sprintf("%d/%d", passed, done), "summary", filepath.Join(outDir, "summary.md"))
	return ctx.Err()
}

func rewriteSummary(dir string, base []Record) error {
	recs, err := readRecords(filepath.Join(dir, "runs.jsonl"))
	if err != nil {
		return err
	}
	f, err := os.Create(filepath.Join(dir, "summary.md"))
	if err != nil {
		return err
	}
	if err := writeSummary(f, "Eval "+filepath.Base(dir), recs, base); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func gitOutput(dir string, args ...string) string {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		return "nogit"
	}
	return string(out)
}
