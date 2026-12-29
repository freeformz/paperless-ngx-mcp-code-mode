package binding

import (
	"encoding/json"
	"fmt"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperless"
	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/spec"
)

// credentials are the operations whose response holds an API token, by
// operationId: the field that holds it, or "" when the whole response is one.
var credentials = map[string]string{
	"profile_retrieve":                   "auth_token",
	"profile_partial_update":             "auth_token",
	"profile_generate_auth_token_create": "",
	"token_create":                       "token",
}

// redact keeps credentials out of op's JSON response before a script sees it:
// the server's own token wherever it appears, and any token that the
// operations in credentials return.
func (b *Binding) redact(op *spec.Operation, data []byte) (json.RawMessage, error) {
	out, err := b.client.ScrubJSON(data)
	if err != nil {
		return nil, fmt.Errorf("binding: %s: %w", op.ID, err)
	}
	field, ok := credentials[op.ID]
	if !ok || string(out) == "null" {
		return out, nil
	}
	redacted, err := json.Marshal(paperless.Redacted)
	if err != nil {
		return nil, fmt.Errorf("binding: %w", err)
	}
	if field == "" {
		return redacted, nil
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(out, &obj) != nil {
		return out, nil // not an object, so it has no such field
	}
	// A user without a token has none to hide.
	if v, ok := obj[field]; !ok || string(v) == "null" || string(v) == `""` {
		return out, nil
	}
	obj[field] = redacted
	return json.Marshal(obj)
}
