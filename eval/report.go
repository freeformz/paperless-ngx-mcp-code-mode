package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// readRecords reads a runs.jsonl.
func readRecords(path string) ([]Record, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Record
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for sc.Scan() {
		var r Record
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		out = append(out, r)
	}
	return out, sc.Err()
}

// cell groups the repeats of one task by one agent against one server.
type cell struct {
	task, agent, server string
}

type stats struct {
	runs, passed         int
	input, output, calls float64 // medians
	duration             float64
}

func summarize(recs []Record) map[cell]stats {
	groups := map[cell][]Record{}
	for _, r := range recs {
		c := cell{r.Task, r.Agent, r.Server}
		groups[c] = append(groups[c], r)
	}
	out := map[cell]stats{}
	for c, rs := range groups {
		s := stats{runs: len(rs)}
		var in, outT, calls, dur []float64
		for _, r := range rs {
			if r.Pass {
				s.passed++
			}
			in = append(in, float64(r.Metrics.InputTokens))
			outT = append(outT, float64(r.Metrics.OutputTokens))
			calls = append(calls, float64(r.Metrics.ToolCalls))
			dur = append(dur, r.Metrics.DurationS)
		}
		s.input, s.output, s.calls, s.duration = median(in), median(outT), median(calls), median(dur)
		out[c] = s
	}
	return out
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	xs = slices.Clone(xs)
	slices.Sort(xs)
	n := len(xs)
	if n%2 == 1 {
		return xs[n/2]
	}
	return (xs[n/2-1] + xs[n/2]) / 2
}

// writeSummary writes summary.md: the tool definitions' cost per server,
// then one row per (task, agent, server), and, with a baseline, how each
// row moved since it.
func writeSummary(w io.Writer, title string, recs, baseline []Record) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", title)

	defs := map[string]*ToolDefs{}
	for _, r := range recs {
		if r.ToolDefs != nil && defs[r.Server] == nil {
			defs[r.Server] = r.ToolDefs
		}
	}
	b.WriteString("## Tool definitions\n\n| server | tools | bytes (tools + instructions) | ~tokens |\n|---|---:|---:|---:|\n")
	for _, s := range sortedKeys(defs) {
		d := defs[s]
		fmt.Fprintf(&b, "| %s | %d | %d + %d | %d |\n", s, d.Tools, d.ToolBytes, d.InstructionBytes, d.Tokens)
	}

	cur := summarize(recs)
	var base map[cell]stats
	if baseline != nil {
		base = summarize(baseline)
	}
	b.WriteString("\n## Runs\n\nMedians over the repeats. Input tokens include cached ones.\n\n")
	b.WriteString("| task | agent | server | passed | input tokens | output tokens | tool calls | seconds |")
	if base != nil {
		b.WriteString(" baseline passed | Δ input tokens |")
	}
	b.WriteString("\n|---|---|---|---:|---:|---:|---:|---:|")
	if base != nil {
		b.WriteString("---:|---:|")
	}
	b.WriteString("\n")
	cells := sortedKeys(cur)
	for _, c := range cells {
		s := cur[c]
		fmt.Fprintf(&b, "| %s | %s | %s | %d/%d | %.0f | %.0f | %.0f | %.0f |",
			c.task, c.agent, c.server, s.passed, s.runs, s.input, s.output, s.calls, s.duration)
		if base != nil {
			if bs, ok := base[c]; ok {
				fmt.Fprintf(&b, " %d/%d | %+.0f |", bs.passed, bs.runs, s.input-bs.input)
			} else {
				b.WriteString(" – | – |")
			}
		}
		b.WriteString("\n")
	}

	// Totals per (agent, server), the comparison that matters most.
	type pair struct{ agent, server string }
	tot := map[pair][2]int{}
	for c, s := range cur {
		p := pair{c.agent, c.server}
		t := tot[p]
		tot[p] = [2]int{t[0] + s.passed, t[1] + s.runs}
	}
	b.WriteString("\n## Pass rate by agent and server\n\n| agent | server | passed |\n|---|---|---:|\n")
	for _, p := range sortedKeys(tot) {
		t := tot[p]
		fmt.Fprintf(&b, "| %s | %s | %d/%d |\n", p.agent, p.server, t[0], t[1])
	}

	var failed []Record
	for _, r := range recs {
		if !r.Pass {
			failed = append(failed, r)
		}
	}
	if len(failed) > 0 {
		b.WriteString("\n## Failures\n\n")
		slices.SortFunc(failed, func(a, b Record) int { return cmp.Compare(a.ID, b.ID) })
		for _, r := range failed {
			why := slices.Clone(r.Reasons)
			if r.Error != "" {
				why = append([]string{r.Error}, why...)
			}
			fmt.Fprintf(&b, "- %s: %s\n", r.ID, oneLine(strings.Join(why, "; "), 300))
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > n {
		s = s[:n] + "…"
	}
	return s
}

func sortedKeys[K comparable, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b K) int { return cmp.Compare(fmt.Sprint(a), fmt.Sprint(b)) })
	return keys
}
