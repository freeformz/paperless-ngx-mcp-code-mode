package binding

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/files"
)

// TestCredentialsStayOutOfTheSandbox checks what a script receives when
// responses, made up here, hold the server's token or another credential.
func TestCredentialsStayOutOfTheSandbox(t *testing.T) {
	const (
		token   = "synthetic-server-token"
		escaped = `synthetic\u002dserver-\u0074oken`
		other   = "synthetic-other-credential"
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		reply := func(status int, body string) {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
		}
		switch r.URL.Path {
		case "/api/profile/":
			if r.Method == http.MethodPatch {
				reply(200, `{"auth_token":"`+other+`","first_name":"B"}`)
				return
			}
			reply(200, `{"auth_token":"`+other+`","first_name":"`+escaped+`","has_usable_password":true,"big":12345678901234567890}`)
		case "/api/profile/generate_auth_token/":
			reply(200, `"`+other+`"`)
		case "/api/token/":
			reply(200, `{"token":"`+other+`"}`)
		case "/api/tags/1/":
			reply(200, `{"id":1,"name":"a `+escaped+`","`+token+`":2,"token":"kept","auth_token":"kept"}`)
		case "/api/tags/2/":
			reply(400, `{"detail":"`+escaped+`"}`)
		case "/api/tags/3/":
			w.Header().Set("Content-Type", "text/plain")
			reply(500, "broken "+token)
		case "/api/documents/1/download/":
			w.Header().Set("Content-Type", "text/plain; note="+token)
			w.Header().Set("Content-Disposition", `attachment; filename="`+token+`.txt"`)
			reply(200, "contents")
		}
	}))
	defer srv.Close()
	downloads, err := files.OpenDownloads(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b, err := New(model(t), client(t, srv.URL, token), Options{Downloads: downloads})
	if err != nil {
		t.Fatal(err)
	}

	res := mustRunScript(t, b, `
const profile = await api.profile_retrieve();
const patched = await api.profile_partial_update({}, { first_name: "B" });
const out = [
  profile.auth_token, profile.first_name, profile.has_usable_password, patched,
  await api.profile_generate_auth_token_create(),
  await api.token_create({}, { username: "u", password: "p" }),
  await api.tags_retrieve({ id: 1 }),
];
const errors = [];
for (const id of [2, 3]) {
  try { await api.tags_retrieve({ id }); } catch (e) { errors.push([e.status, e.body, e.message]); }
}
return { out, errors, file: await api.documents_download_retrieve({ id: 1 }) };
`)
	got := string(res.Result)
	for _, secret := range []string{token, escaped, other, `synthetic\\u002d`} {
		if strings.Contains(got, secret) {
			t.Errorf("the result holds %q:\n%.2000s", secret, got)
		}
	}
	want := `{"out":["[REDACTED]","[REDACTED]",true,{"auth_token":"[REDACTED]","first_name":"B"},"[REDACTED]",{"token":"[REDACTED]"},` +
		`{"[REDACTED]":2,"auth_token":"kept","id":1,"name":"a [REDACTED]","token":"kept"}],` +
		`"errors":[[400,{"detail":"[REDACTED]"},"tags_retrieve: 400 Bad Request: {\"detail\":\"[REDACTED]\"}"],` +
		`[500,"broken [REDACTED]","tags_retrieve: 500 Internal Server Error: broken [REDACTED]"]],`
	if !strings.HasPrefix(got, want) {
		t.Errorf("Result =\n%.2000s\nwant it to start\n%s", got, want)
	}
	if !strings.Contains(got, `"filename":"[REDACTED].txt"`) || !strings.Contains(got, `"contentType":"text/plain; note=[REDACTED]"`) {
		t.Errorf("the download's name and type aren't redacted:\n%.2000s", got[max(0, len(got)-600):])
	}
	// The path names the file that was written.
	path := mustRunScript(t, b, `return (await api.documents_download_retrieve({ id: 1 })).path;`)
	name := strings.Trim(string(path.Result), `"`)
	if data, err := os.ReadFile(name); err != nil || string(data) != "contents" {
		t.Errorf("reading the download: %q, %v", data, err)
	}
}
