package server

import (
	"slices"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/policy"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/spec"
)

// policyView is what search, describe and execute show of the policies:
// every policy's verdict on every operation, worked out once at startup
// with the arguments unknown.
type policyView struct {
	policies []policy.Policy
	verdicts map[string][]policy.Verdict
	pops     map[string]policy.Op
}

func newPolicyView(m *spec.Model, s policy.Set) policyView {
	v := policyView{policies: s.Policies(), verdicts: map[string][]policy.Verdict{}, pops: map[string]policy.Op{}}
	for _, op := range m.Operations {
		pop := PolicyOp(op)
		v.pops[op.ID] = pop
		v.verdicts[op.ID] = s.Classify(pop)
	}
	return v
}

// PolicyOp is what the policies see of op.
func PolicyOp(op spec.Operation) policy.Op {
	return policy.NewOp(op.ID, op.Method, op.Path, op.Tags, op.IsWrite)
}

// blocked reports whether some policy refuses every call of id.
func (v policyView) blocked(id string) bool {
	return slices.Contains(v.verdicts[id], policy.Refuses)
}

// notes are describe's lines about the policies and id.
func (v policyView) notes(id string) []string {
	var lines []string
	for i, x := range v.verdicts[id] {
		p := v.policies[i]
		switch {
		case x == policy.Refuses && p.IsDefault():
			lines = append(lines, "Blocked by policy "+p.Name+": the server is read-only by default, so execute refuses it; PAPERLESS_MCP_POLICIES can allow writes.")
		case x == policy.Refuses:
			lines = append(lines, "Blocked by policy "+p.Name+", so execute refuses it: "+p.Short())
		case x == policy.MayRefuse:
			lines = append(lines, "May be refused by policy "+p.Name+", depending on params or body: "+p.Short())
		}
	}
	return lines
}

// readOnly reports whether the policies refuse every operation that doesn't
// only read, whatever its arguments.
func (v policyView) readOnly() bool {
	for id, pop := range v.pops {
		if !pop.OnlyReads && !v.blocked(id) {
			return false
		}
	}
	return true
}
