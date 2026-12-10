package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Task is one directory under eval/tasks: task.yaml, check.cel, and
// optionally files/, which is copied into the run's upload directory.
type Task struct {
	Name string `yaml:"-"`
	Dir  string `yaml:"-"`
	// Prompt is what the agent is asked, a template over Vars. It says what
	// to achieve and names no tools, so it reads the same to every server.
	Prompt string   `yaml:"prompt"`
	Tags   []string `yaml:"tags"`
	// Writes runs the task with the server's WriteEnv (for code mode, the
	// NONE policy); otherwise the server runs with its defaults.
	Writes   bool     `yaml:"writes"`
	Timeout  Duration `yaml:"timeout"`
	MaxTurns int      `yaml:"max_turns"`
	// Queries are API GETs (paths starting /api/) run after the agent ends;
	// each result is a CEL variable named by its key.
	Queries map[string]string `yaml:"queries"`
	// Preamble is a file, relative to the task's directory, whose text goes
	// before the prompt: rules several tasks share.
	Preamble string `yaml:"preamble"`
	// Services are what paperless runs with besides Redis: "tika" adds
	// Tika and Gotenberg, for email and office documents.
	Services []string `yaml:"services"`

	// Overlay is the task's seed.yaml, if it has one: what its runs load on
	// top of the base seed.
	Overlay *Seed `yaml:"-"`

	Checks []*Check `yaml:"-"`
	// HasFiles is whether files/ exists.
	HasFiles bool `yaml:"-"`
}

const (
	defaultTimeout  = 5 * time.Minute
	defaultMaxTurns = 30
)

// Duration is a time.Duration written like "90s" or "5m".
type Duration time.Duration

func (d *Duration) UnmarshalText(b []byte) error {
	v, err := time.ParseDuration(string(b))
	if err != nil {
		return err
	}
	if v <= 0 {
		return fmt.Errorf("duration %s: must be positive", b)
	}
	*d = Duration(v)
	return nil
}

// LoadTasks reads every task directory under dir, sorted by name.
func LoadTasks(dir string) ([]*Task, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var tasks []*Task
	var errs []error
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		t, err := LoadTask(filepath.Join(dir, e.Name()))
		if err != nil {
			errs = append(errs, err)
			continue
		}
		tasks = append(tasks, t)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	if len(tasks) == 0 {
		return nil, fmt.Errorf("%s: no tasks", dir)
	}
	return tasks, nil
}

// LoadTask reads one task directory and compiles its checks.
func LoadTask(dir string) (*Task, error) {
	t := &Task{Name: filepath.Base(dir), Dir: dir}
	b, err := os.ReadFile(filepath.Join(dir, "task.yaml"))
	if err != nil {
		return nil, fmt.Errorf("task %s: %w", t.Name, err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(t); err != nil {
		return nil, fmt.Errorf("task %s: task.yaml: %w", t.Name, err)
	}
	if strings.TrimSpace(t.Prompt) == "" {
		return nil, fmt.Errorf("task %s: no prompt", t.Name)
	}
	if t.Preamble != "" {
		pre, err := os.ReadFile(filepath.Join(dir, t.Preamble))
		if err != nil {
			return nil, fmt.Errorf("task %s: preamble: %w", t.Name, err)
		}
		t.Prompt = strings.TrimSpace(string(pre)) + "\n\n" + t.Prompt
	}
	for _, s := range t.Services {
		if !slices.Contains(services, s) {
			return nil, fmt.Errorf("task %s: service %q is not one of %v", t.Name, s, services)
		}
	}
	if _, err := expand(t.Prompt, Vars{}); err != nil {
		return nil, fmt.Errorf("task %s: prompt: %w", t.Name, err)
	}
	if t.Timeout == 0 {
		t.Timeout = Duration(defaultTimeout)
	}
	if t.MaxTurns == 0 {
		t.MaxTurns = defaultMaxTurns
	}
	for name, path := range t.Queries {
		if slices.Contains(reservedVars, name) {
			return nil, fmt.Errorf("task %s: query %q: the name is taken by a built-in variable", t.Name, name)
		}
		if !strings.HasPrefix(path, "/api/") {
			return nil, fmt.Errorf("task %s: query %s: path %q doesn't start with /api/", t.Name, name, path)
		}
	}
	src, err := os.ReadFile(filepath.Join(dir, "check.cel"))
	if err != nil {
		return nil, fmt.Errorf("task %s: %w", t.Name, err)
	}
	if t.Checks, err = compileChecks(string(src), t.Queries); err != nil {
		return nil, fmt.Errorf("task %s: check.cel: %w", t.Name, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "seed.yaml")); err == nil {
		if t.Overlay, err = readSeed(dir); err != nil {
			return nil, fmt.Errorf("task %s: %w", t.Name, err)
		}
	}
	st, err := os.Stat(filepath.Join(dir, "files"))
	switch {
	case err == nil:
		t.HasFiles = st.IsDir()
	case !errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("task %s: %w", t.Name, err)
	}
	return t, nil
}

// services are the Task.Services paperlesstest can run.
var services = []string{"tika"}

// seed is the base seed with the task's overlay.
func (t *Task) seed(base *Seed) (*Seed, error) {
	s, err := base.With(t.Overlay)
	if err != nil {
		return nil, fmt.Errorf("task %s: seed.yaml: %w", t.Name, err)
	}
	return s, nil
}

// selectTasks keeps the named tasks (comma-separated) and those with any of
// the tags; empty lists keep everything.
func selectTasks(all []*Task, names, tags string) ([]*Task, error) {
	out := all
	if names != "" {
		var err error
		if out, err = pick(all, names, func(t *Task) string { return t.Name }); err != nil {
			return nil, fmt.Errorf("-tasks: %w", err)
		}
	}
	if tags != "" {
		want := strings.Split(tags, ",")
		out = slices.DeleteFunc(slices.Clone(out), func(t *Task) bool {
			return !slices.ContainsFunc(t.Tags, func(tag string) bool { return slices.Contains(want, tag) })
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no task matches -tasks %q -tags %q", names, tags)
	}
	return out, nil
}
