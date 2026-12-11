package main

import (
	"bytes"
	"fmt"
	"os"
	"slices"
	"strings"
	"text/template"

	"go.yaml.in/yaml/v3"
)

// Config is eval/config.yaml: the agents and servers the harness can run.
// Each task runs once per (agent, server, repeat).
type Config struct {
	Agents  []Agent  `yaml:"agents"`
	Servers []Server `yaml:"servers"`
}

// Agent is one model behind one CLI.
type Agent struct {
	Name string `yaml:"name"`
	// Kind picks the adapter: "claude", "codex" or "hermes".
	Kind  string `yaml:"kind"`
	Model string `yaml:"model"`
	// Provider is a hermes agent's inference provider, with Model.
	Provider string `yaml:"provider"`
	// Profile, for a hermes agent instead of Model and Provider, runs the
	// model that Hermes profile is set to when the eval starts.
	Profile string `yaml:"profile"`
	// hermesModel is Profile's model section, read by resolveProfiles.
	hermesModel map[string]any
	// CLI is the program to run, if not the kind's name on PATH.
	CLI string `yaml:"cli"`
	// Args are added to the CLI's command line.
	Args []string `yaml:"args"`
}

// Server is one MCP server under test.
type Server struct {
	Name string `yaml:"name"`
	// Repo and Ref, when set, build the server from a git ref: the ref is
	// exported (git archive) into a temporary directory, and Build runs
	// there. Without them, Build runs in the repository root.
	Repo string `yaml:"repo"`
	Ref  string `yaml:"ref"`
	// Build is the command that builds the server, run once per eval run.
	Build []string `yaml:"build"`
	// Command starts the server on stdio.
	Command []string `yaml:"command"`
	// Env is set for every task; WriteEnv is added for tasks that write.
	// PAPERLESS_URL and PAPERLESS_TOKEN are always set, and no other
	// PAPERLESS_ variable is inherited.
	Env      map[string]string `yaml:"env"`
	WriteEnv map[string]string `yaml:"write_env"`
	// TagEnv is added, after WriteEnv, for tasks with the tag: such as the
	// call policy a real deployment would run those tasks under.
	TagEnv map[string]map[string]string `yaml:"tag_env"`
}

// Vars are what config and task templates can use, as {{.Name}}.
type Vars struct {
	// Root is the repository root.
	Root string
	// BinDir holds the servers' built binaries for this eval run.
	BinDir string
	// SrcDir is where a server with Repo and Ref was exported.
	SrcDir string
	// UploadDir and DownloadDir are per run: the task's files are copied
	// into UploadDir, and the checks read DownloadDir.
	UploadDir   string
	DownloadDir string
}

var agentKinds = []string{"claude", "codex", "hermes"}

func (a Agent) cli() string {
	if a.CLI != "" {
		return a.CLI
	}
	return a.Kind
}

// LoadConfig reads and checks a config file.
func LoadConfig(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := c.check(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &c, nil
}

func (c *Config) check() error {
	if len(c.Agents) == 0 || len(c.Servers) == 0 {
		return fmt.Errorf("needs at least one agent and one server")
	}
	seen := map[string]bool{}
	for _, a := range c.Agents {
		if err := checkName("agent", a.Name, seen); err != nil {
			return err
		}
		if !slices.Contains(agentKinds, a.Kind) {
			return fmt.Errorf("agent %s: kind %q is not one of %v", a.Name, a.Kind, agentKinds)
		}
		if err := a.checkHermes(); err != nil {
			return fmt.Errorf("agent %s: %w", a.Name, err)
		}
	}
	seen = map[string]bool{}
	for _, s := range c.Servers {
		if err := checkName("server", s.Name, seen); err != nil {
			return err
		}
		if len(s.Command) == 0 {
			return fmt.Errorf("server %s: no command", s.Name)
		}
		if (s.Repo == "") != (s.Ref == "") {
			return fmt.Errorf("server %s: repo and ref go together", s.Name)
		}
		envs := []map[string]string{s.Env, s.WriteEnv}
		for _, e := range s.TagEnv {
			envs = append(envs, e)
		}
		var vals []string
		for _, e := range envs {
			for k, v := range e {
				if k == "PAPERLESS_URL" || k == "PAPERLESS_TOKEN" {
					return fmt.Errorf("server %s: %s is set by the harness", s.Name, k)
				}
				vals = append(vals, v)
			}
		}
		// Every template must parse now, not halfway through a run.
		for _, t := range slices.Concat(s.Build, s.Command, vals) {
			if _, err := expand(t, Vars{}); err != nil {
				return fmt.Errorf("server %s: %w", s.Name, err)
			}
		}
	}
	return nil
}

// checkHermes checks the fields only hermes agents have: a profile, or a
// model with its provider.
func (a Agent) checkHermes() error {
	if a.Kind != "hermes" {
		if a.Profile != "" || a.Provider != "" {
			return fmt.Errorf("profile and provider are for hermes agents")
		}
		return nil
	}
	switch {
	case a.Profile != "" && (a.Model != "" || a.Provider != ""):
		return fmt.Errorf("a profile, or a model and provider, not both")
	case a.Profile == "" && (a.Model == "" || a.Provider == ""):
		return fmt.Errorf("needs a profile, or a model and provider")
	case strings.ContainsAny(a.Profile, "/\\") || a.Profile == "." || a.Profile == "..":
		return fmt.Errorf("profile %q is not a profile name", a.Profile)
	}
	return nil
}

func checkName(what, name string, seen map[string]bool) error {
	if name == "" || strings.ContainsAny(name, " /,") {
		return fmt.Errorf("%s name %q: needs a name without spaces, slashes or commas", what, name)
	}
	if seen[name] {
		return fmt.Errorf("%s %s is listed twice", what, name)
	}
	seen[name] = true
	return nil
}

// expand fills in a template's {{.Var}}s. A missing field is an error.
func expand(s string, v Vars) (string, error) {
	t, err := template.New("").Option("missingkey=error").Parse(s)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if err := t.Execute(&b, v); err != nil {
		return "", err
	}
	return b.String(), nil
}

func expandAll(ss []string, v Vars) ([]string, error) {
	out := make([]string, len(ss))
	for i, s := range ss {
		var err error
		if out[i], err = expand(s, v); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// select keeps the agents and servers named in the comma-separated lists;
// an empty list keeps all of them.
func (c *Config) selectNames(agents, servers string) error {
	var err error
	if c.Agents, err = pick(c.Agents, agents, func(a Agent) string { return a.Name }); err != nil {
		return fmt.Errorf("-agents: %w", err)
	}
	if c.Servers, err = pick(c.Servers, servers, func(s Server) string { return s.Name }); err != nil {
		return fmt.Errorf("-servers: %w", err)
	}
	return nil
}

func pick[T any](all []T, list string, name func(T) string) ([]T, error) {
	if list == "" {
		return all, nil
	}
	var out []T
	for n := range strings.SplitSeq(list, ",") {
		i := slices.IndexFunc(all, func(t T) bool { return name(t) == n })
		if i < 0 {
			return nil, fmt.Errorf("no %q", n)
		}
		out = append(out, all[i])
	}
	return out, nil
}
