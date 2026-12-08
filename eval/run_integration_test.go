package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/testcontainers/testcontainers-go"
)

// One cell end to end, as config.yaml's code-mode server runs it, with a
// scripted agent in place of a model: a fresh paperless-ngx, the seed, the
// server's tool definitions measured, the agent, the queries and the checks.
func TestRunJob(t *testing.T) {
	if testing.Short() {
		t.Skip("-short skips tests that start a paperless-ngx container")
	}
	testcontainers.SkipIfProviderIsNotHealthy(t)
	cfg, err := LoadConfig("config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.selectNames("", "code-mode"); err != nil {
		t.Fatal(err)
	}
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	built, err := buildServers(t.Context(), cfg.Servers, root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	task, err := LoadTask("tasks/count-invoices-2025")
	if err != nil {
		t.Fatal(err)
	}
	seed, err := LoadSeed("seed")
	if err != nil {
		t.Fatal(err)
	}
	seedFiles, err := seed.Files()
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := os.Mkdir(filepath.Join(out, "transcripts"), 0o700); err != nil {
		t.Fatal(err)
	}
	h := &harness{seed: seed, seedFiles: seedFiles, outDir: out}

	// A failing answer is covered by the task's cases.json; this checks the
	// plumbing, which one passing run exercises.
	cli := fakeCLI(t, []string{turn("a"), evResult}, "")
	rec := h.runJob(t.Context(), job{task: task, agent: Agent{Name: "fake", Kind: "claude", CLI: cli}, server: built[0], repeat: 1})
	if !rec.Pass || rec.Answer != "11" {
		t.Errorf("pass = %v, answer %q (error %q, reasons %v)", rec.Pass, rec.Answer, rec.Error, rec.Reasons)
	}
	if rec.ToolDefs == nil || rec.ToolDefs.Tools != 3 {
		t.Errorf("tool definitions: %+v", rec.ToolDefs)
	}
	if rec.SeedVersion != seed.Version || rec.Metrics.ToolCalls != 1 {
		t.Errorf("record: %+v", rec)
	}
	if _, err := os.Stat(filepath.Join(out, "transcripts", rec.ID+".jsonl")); err != nil {
		t.Error(err)
	}
}
