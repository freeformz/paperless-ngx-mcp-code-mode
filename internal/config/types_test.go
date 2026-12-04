package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// unmarshalCase is one UnmarshalText input. want is the expected String()
// after a successful parse; wantErr is a substring of the expected error.
type unmarshalCase struct {
	in      string
	want    string
	wantErr string
}

type textValue interface {
	UnmarshalText([]byte) error
	String() string
}

func runUnmarshal[T any, P interface {
	*T
	textValue
}](t *testing.T, cases []unmarshalCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			var v T
			p := P(&v)
			err := p.UnmarshalText([]byte(tc.in))
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("UnmarshalText(%q) = nil error, want error containing %q (got value %s)", tc.in, tc.wantErr, p.String())
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("UnmarshalText(%q) error = %q, want it to contain %q", tc.in, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("UnmarshalText(%q) error = %v", tc.in, err)
			}
			if got := p.String(); got != tc.want {
				t.Errorf("UnmarshalText(%q) then String() = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestBaseURL(t *testing.T) {
	runUnmarshal[BaseURL](t, []unmarshalCase{
		{in: "https://paperless.example.com", want: "https://paperless.example.com"},
		{in: "https://paperless.example.com/", want: "https://paperless.example.com"},
		{in: "http://localhost:8000/paperless/", want: "http://localhost:8000/paperless"},
		{in: "https://host/a//", want: "https://host/a"},
		{in: "", wantErr: "blank"},
		{in: "   ", wantErr: "blank"},
		{in: " https://host", wantErr: "whitespace"},
		{in: "ftp://host", wantErr: "scheme"},
		{in: "paperless.example.com", wantErr: "scheme"},
		{in: "https://", wantErr: "no host"},
		{in: "https://host?x=1", wantErr: "query"},
		{in: "https://host?", wantErr: "query"},
		{in: "https://host#frag", wantErr: "fragment"},
		{in: "https://host:bad", wantErr: "invalid URL"},
	})
}

func TestBaseURLRejectsCredentialsWithoutEchoing(t *testing.T) {
	var b BaseURL
	err := b.UnmarshalText([]byte("https://user:s3cret@host"))
	if err == nil {
		t.Fatal("UnmarshalText accepted a URL with credentials")
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Errorf("error %q echoes the password", err)
	}
}

func TestBaseURLAccessors(t *testing.T) {
	var zero BaseURL
	if zero.URL() != nil || zero.String() != "" {
		t.Errorf("zero BaseURL: URL() = %v, String() = %q; want nil and empty", zero.URL(), zero.String())
	}

	var b BaseURL
	if err := b.UnmarshalText([]byte("https://host/base/")); err != nil {
		t.Fatal(err)
	}
	u := b.URL()
	u.Path = "/changed"
	if got := b.String(); got != "https://host/base" {
		t.Errorf("changing URL()'s result changed the BaseURL: String() = %q", got)
	}
}

const secret = "tok3n-s3cret"

func TestTokenUnmarshal(t *testing.T) {
	for _, in := range []string{"", "  ", " " + secret, secret + "\n"} {
		var tok Token
		err := tok.UnmarshalText([]byte(in))
		if err == nil {
			t.Errorf("UnmarshalText(%q) = nil error, want an error", in)
			continue
		}
		if strings.Contains(err.Error(), secret) {
			t.Errorf("UnmarshalText(%q) error %q echoes the token", in, err)
		}
	}

	var tok Token
	if tok.Reveal() != "" {
		t.Errorf("zero Token Reveal() = %q, want empty", tok.Reveal())
	}
	if err := tok.UnmarshalText([]byte(secret)); err != nil {
		t.Fatal(err)
	}
	if got := tok.Reveal(); got != secret {
		t.Errorf("Reveal() = %q, want %q", got, secret)
	}
}

func TestTokenRedaction(t *testing.T) {
	var tok Token
	if err := tok.UnmarshalText([]byte(secret)); err != nil {
		t.Fatal(err)
	}
	exported := struct{ Token Token }{tok}
	unexported := struct{ token Token }{tok}

	outputs := map[string]string{}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%d", "%x"} {
		outputs["Token "+verb] = fmt.Sprintf(verb, tok)
		outputs["*Token "+verb] = fmt.Sprintf(verb, &tok)
		outputs["exported field "+verb] = fmt.Sprintf(verb, exported)
		outputs["unexported field "+verb] = fmt.Sprintf(verb, unexported)
	}
	outputs["String"] = tok.String()

	js, err := json.Marshal(exported)
	if err != nil {
		t.Fatal(err)
	}
	outputs["json"] = string(js)

	var text, jsonLog bytes.Buffer
	slog.New(slog.NewTextHandler(&text, nil)).Info("m", "token", tok, "cfg", exported)
	slog.New(slog.NewJSONHandler(&jsonLog, nil)).Info("m", "token", tok, "cfg", exported)
	outputs["slog text"] = text.String()
	outputs["slog json"] = jsonLog.String()

	for name, out := range outputs {
		if strings.Contains(out, secret) {
			t.Errorf("%s leaks the token: %s", name, out)
		}
	}
	if !strings.Contains(outputs["json"], redacted) || !strings.Contains(outputs["slog text"], redacted) {
		t.Errorf("redaction marker missing: json=%s slog=%s", outputs["json"], outputs["slog text"])
	}
}

func TestByteSize(t *testing.T) {
	runUnmarshal[ByteSize](t, []unmarshalCase{
		{in: "64MiB", want: "64MiB"},
		{in: "64 MiB", want: "64MiB"},
		{in: "24KiB", want: "24KiB"},
		{in: "1536KiB", want: "1536KiB"},
		{in: "1024KiB", want: "1MiB"},
		{in: "2GiB", want: "2GiB"},
		{in: "100", want: "100"},
		{in: "2048", want: "2KiB"},
		{in: "", wantErr: "blank"},
		{in: " 64MiB", wantErr: "whitespace"},
		{in: "64  MiB", wantErr: "invalid size"},
		{in: "64MB", wantErr: "invalid size"},
		{in: "64KB", wantErr: "invalid size"},
		{in: "64mib", wantErr: "invalid size"},
		{in: "1.5MiB", wantErr: "invalid size"},
		{in: "-5", wantErr: "invalid size"},
		{in: "+5", wantErr: "invalid size"},
		{in: "MiB", wantErr: "invalid size"},
		{in: "0", wantErr: "greater than zero"},
		{in: "0KiB", wantErr: "greater than zero"},
		{in: "8589934592GiB", wantErr: "too large"},
		{in: "99999999999999999999", wantErr: "too large"},
	})
}

func TestOutputSize(t *testing.T) {
	runUnmarshal[OutputSize](t, []unmarshalCase{
		{in: "8KiB", want: "8KiB"},
		{in: "8192", want: "8KiB"},
		{in: "24KiB", want: "24KiB"},
		{in: "1MiB", want: "1MiB"},
		{in: "8191", wantErr: "at least 8KiB"},
		{in: "4KiB", wantErr: "at least 8KiB"},
		{in: "0", wantErr: "greater than zero"},
		{in: "64MB", wantErr: "invalid size"},
		{in: "", wantErr: "blank"},
	})
}

func TestPositiveDuration(t *testing.T) {
	runUnmarshal[PositiveDuration](t, []unmarshalCase{
		{in: "30s", want: "30s"},
		{in: "1m30s", want: "1m30s"},
		{in: "", wantErr: "blank"},
		{in: "30", wantErr: "invalid duration"},
		{in: "0s", wantErr: "greater than zero"},
		{in: "-1s", wantErr: "greater than zero"},
	})
	var d PositiveDuration
	if err := d.UnmarshalText([]byte("2m")); err != nil {
		t.Fatal(err)
	}
	if d.D() != 2*time.Minute {
		t.Errorf("D() = %v, want 2m", d.D())
	}
}

func TestPositiveInt(t *testing.T) {
	runUnmarshal[PositiveInt](t, []unmarshalCase{
		{in: "200", want: "200"},
		{in: "1", want: "1"},
		{in: "", wantErr: "blank"},
		{in: "abc", wantErr: "invalid integer"},
		{in: "1.5", wantErr: "invalid integer"},
		{in: "0", wantErr: "greater than zero"},
		{in: "-3", wantErr: "greater than zero"},
	})
}

func TestAbsPath(t *testing.T) {
	abs := filepath.Join(t.TempDir(), "not", "yet", "created")
	runUnmarshal[AbsPath](t, []unmarshalCase{
		{in: abs, want: abs},
		{in: abs + string(filepath.Separator) + ".." + string(filepath.Separator) + "created", want: abs},
		{in: "", wantErr: "blank"},
		{in: "relative/path", wantErr: "absolute"},
	})
}

// tempDir returns a new temporary directory with symlinks resolved: on macOS
// t.TempDir() is under /var, which is a symlink to /private/var.
func tempDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestExistingDir(t *testing.T) {
	dir := tempDir(t)
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(tempDir(t), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	runUnmarshal[ExistingDir](t, []unmarshalCase{
		{in: dir, want: dir},
		{in: link, want: dir},
		{in: "", wantErr: "blank"},
		{in: "relative", wantErr: "absolute"},
		{in: filepath.Join(dir, "missing"), wantErr: "missing"},
		{in: file, wantErr: "not a directory"},
	})
}

func TestUploadDirs(t *testing.T) {
	a, b := tempDir(t), tempDir(t)
	sep := string(os.PathListSeparator)
	runUnmarshal[UploadDirs](t, []unmarshalCase{
		{in: a, want: a},
		{in: a + sep + b, want: a + sep + b},
		{in: "", wantErr: "blank"},
		{in: a + sep + sep + b, wantErr: "empty entry"},
		{in: a + sep, wantErr: "empty entry"},
		{in: a + sep + "relative", wantErr: "absolute"},
		{in: a + sep + filepath.Join(b, "missing"), wantErr: "missing"},
	})
}
