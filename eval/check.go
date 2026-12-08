package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"cel.dev/cel-go/cel"
	"cel.dev/cel-go/ext"
)

// A Check is one CEL expression from check.cel that must be true after a
// run. check.cel holds one or more expressions separated by blank lines; a
// leading // comment names the check in failure reasons.
type Check struct {
	Name string
	Expr string
	prg  cel.Program
}

// The variables every check can use, besides the task's queries:
//   - answer: the agent's final message
//   - downloads: the files in the run's download directory, each
//     {name, size, sha256}, with name relative to that directory
//   - files: the seed's and the task's files by name, each {size, sha256}
var reservedVars = []string{"answer", "downloads", "files"}

func checkEnv(queries map[string]string) (*cel.Env, error) {
	opts := []cel.EnvOption{
		cel.Variable("answer", cel.StringType),
		cel.Variable("downloads", cel.ListType(cel.DynType)),
		cel.Variable("files", cel.MapType(cel.StringType, cel.DynType)),
		ext.Strings(), ext.Lists(), ext.Sets(),
	}
	for name := range queries {
		opts = append(opts, cel.Variable(name, cel.DynType))
	}
	return cel.NewEnv(opts...)
}

func compileChecks(src string, queries map[string]string) ([]*Check, error) {
	env, err := checkEnv(queries)
	if err != nil {
		return nil, err
	}
	var checks []*Check
	for i, block := range splitBlocks(src) {
		c := &Check{Name: fmt.Sprintf("check %d", i+1), Expr: block}
		if first, _, _ := strings.Cut(block, "\n"); strings.HasPrefix(first, "//") {
			c.Name = strings.TrimSpace(strings.TrimPrefix(first, "//"))
		}
		ast, iss := env.Compile(block)
		if iss.Err() != nil {
			return nil, fmt.Errorf("%s: %w", c.Name, iss.Err())
		}
		if ast.OutputType() != cel.BoolType && ast.OutputType() != cel.DynType {
			return nil, fmt.Errorf("%s: is %s, not bool", c.Name, ast.OutputType())
		}
		if c.prg, err = env.Program(ast, cel.CostLimit(1_000_000)); err != nil {
			return nil, fmt.Errorf("%s: %w", c.Name, err)
		}
		checks = append(checks, c)
	}
	if len(checks) == 0 {
		return nil, fmt.Errorf("no checks")
	}
	return checks, nil
}

// splitBlocks splits on blank lines and drops blocks that are all comments.
func splitBlocks(src string) []string {
	var out []string
	for b := range strings.SplitSeq(strings.ReplaceAll(src, "\r\n", "\n"), "\n\n") {
		b = strings.TrimSpace(b)
		code := false
		for l := range strings.SplitSeq(b, "\n") {
			if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "//") {
				code = true
			}
		}
		if code {
			out = append(out, b)
		}
	}
	return out
}

// runChecks evaluates every check against vars and returns the reasons the
// run failed: one per check that is false or errors. None means it passed.
func runChecks(checks []*Check, vars map[string]any) []string {
	var reasons []string
	for _, c := range checks {
		out, _, err := c.prg.Eval(vars)
		switch {
		case err != nil:
			reasons = append(reasons, fmt.Sprintf("%s: %v", c.Name, err))
		case out.Value() != true:
			reasons = append(reasons, c.Name+": false")
		}
	}
	return reasons
}

// decodeJSON decodes an API response so CEL sees integers as int, not
// double: 3 == 3.0 holds in CEL, but list membership and map keys compare
// exactly.
func decodeJSON(b []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return normalize(v), nil
}

func normalize(v any) any {
	switch v := v.(type) {
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return i
		}
		f, _ := v.Float64()
		return f
	case map[string]any:
		for k, e := range v {
			v[k] = normalize(e)
		}
	case []any:
		for i, e := range v {
			v[i] = normalize(e)
		}
	}
	return v
}
