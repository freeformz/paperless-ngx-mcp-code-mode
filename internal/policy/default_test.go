package policy_test

import (
	"os"
	"testing"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/policy"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/spec"
)

// TestDefaultMatchesReadOnly checks that the built-in policy blocks exactly
// what PAPERLESS_MCP_READ_ONLY=true blocked before policies (#12): every
// write but the three POSTs that only read.
func TestDefaultMatchesReadOnly(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/schema.json")
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := spec.Build(t.Context(), raw)
	if err != nil {
		t.Fatal(err)
	}
	// The allow-list as #12 shipped it, written out again on purpose.
	allowed := map[string]bool{"documents_selection_data_create": true, "storage_paths_test": true, "bulk_download": true}
	d := policy.Default()
	blocked := 0
	for _, op := range m.Operations {
		want := op.IsWrite && !allowed[op.ID]
		pop := policy.NewOp(op.ID, op.Method, op.Path, op.Tags, op.IsWrite)
		verdicts := d.Classify(pop)
		if got := verdicts[0] == policy.Refuses; got != want {
			t.Errorf("%s: blocked %v, want %v", op.ID, got, want)
		}
		if got := len(d.Check(pop, nil, nil, true)) > 0; got != want {
			t.Errorf("%s: Check refuses %v, want %v", op.ID, got, want)
		}
		if want {
			blocked++
		}
	}
	ids := make([]string, len(m.Operations))
	for i, op := range m.Operations {
		ids[i] = op.ID
	}
	if missing := policy.MissingFromAllowList(ids); len(missing) != 0 {
		t.Errorf("allow-listed operations missing from the fixture: %v", missing)
	}
	if blocked < 80 {
		t.Errorf("only %d operations blocked; is the fixture right?", blocked)
	}
}
