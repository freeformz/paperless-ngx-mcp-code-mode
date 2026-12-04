package config

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// errBlank is returned for values that are empty or only whitespace. env's
// notEmpty catches an empty value but not one made of spaces.
var errBlank = errors.New("value is blank")

// checkTrimmed rejects blank values and values with surrounding whitespace,
// which are almost always copy-paste mistakes.
func checkTrimmed(s string) error {
	if strings.TrimSpace(s) == "" {
		return errBlank
	}
	if strings.TrimSpace(s) != s {
		return errors.New("value has leading or trailing whitespace")
	}
	return nil
}

// BaseURL is the Paperless-ngx base URL: absolute http or https, with a host,
// and no credentials, query or fragment. A trailing slash on the path is
// dropped, so https://host/paperless/ and https://host/paperless are the same.
type BaseURL struct {
	u *url.URL
}

// UnmarshalText implements encoding.TextUnmarshaler.
func (b *BaseURL) UnmarshalText(text []byte) error {
	s := string(text)
	if err := checkTrimmed(s); err != nil {
		return err
	}
	u, err := url.Parse(s)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	switch {
	case u.Scheme != "http" && u.Scheme != "https":
		return fmt.Errorf("URL scheme must be http or https, got %q", u.Scheme)
	case u.User != nil:
		// Never echo the URL here: it holds credentials.
		return errors.New("URL must not contain credentials; use PAPERLESS_TOKEN")
	case u.Host == "":
		return errors.New("URL has no host")
	case u.RawQuery != "" || u.ForceQuery:
		return errors.New("URL must not have a query")
	case u.Fragment != "":
		return errors.New("URL must not have a fragment")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	b.u = u
	return nil
}

// URL returns a copy of the URL, or nil if b is unset.
func (b BaseURL) URL() *url.URL {
	if b.u == nil {
		return nil
	}
	c := *b.u
	return &c
}

// String returns the URL, or "" if b is unset.
func (b BaseURL) String() string {
	if b.u == nil {
		return ""
	}
	return b.u.String()
}

// redacted is what every formatting of a Token prints.
const redacted = "[REDACTED]"

// Token is the Paperless-ngx API token. Every way of printing, logging or
// marshalling it gives "[REDACTED]"; only Reveal returns the secret.
//
// The value sits behind a pointer so that fmt, printing a struct with an
// unexported Token field (which it can't call methods on), shows an address
// rather than the secret.
type Token struct {
	p *string
}

// UnmarshalText implements encoding.TextUnmarshaler. Its errors never
// include the value.
func (t *Token) UnmarshalText(text []byte) error {
	s := string(text)
	if err := checkTrimmed(s); err != nil {
		return err
	}
	t.p = &s
	return nil
}

// Reveal returns the secret token, or "" if t is unset. Only the HTTP client
// that authenticates to Paperless-ngx should call it.
func (t Token) Reveal() string {
	if t.p == nil {
		return ""
	}
	return *t.p
}

// Format implements fmt.Formatter, so every verb, %d and %x included, prints
// the redaction.
func (Token) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, redacted) }

// String implements fmt.Stringer.
func (Token) String() string { return redacted }

// MarshalText implements encoding.TextMarshaler, which encoding/json uses.
func (Token) MarshalText() ([]byte, error) { return []byte(redacted), nil }

// LogValue implements slog.LogValuer.
func (Token) LogValue() slog.Value { return slog.StringValue(redacted) }

// ByteSize is a number of bytes. Its text form is a positive integer,
// optionally followed by an IEC unit: KiB, MiB or GiB (case-sensitive, with
// an optional single space before it). SI units (KB, MB) are rejected because
// they are ambiguous.
type ByteSize int64

var byteUnits = []struct {
	name string
	size int64
}{
	{"GiB", 1 << 30},
	{"MiB", 1 << 20},
	{"KiB", 1 << 10},
}

// UnmarshalText implements encoding.TextUnmarshaler.
func (b *ByteSize) UnmarshalText(text []byte) error {
	s := string(text)
	if err := checkTrimmed(s); err != nil {
		return err
	}
	num, mult := s, int64(1)
	for _, u := range byteUnits {
		if n, ok := strings.CutSuffix(s, u.name); ok {
			num, mult = strings.TrimSuffix(n, " "), u.size
			break
		}
	}
	if num == "" || strings.Trim(num, "0123456789") != "" {
		return fmt.Errorf("invalid size %q: want a positive integer, optionally followed by KiB, MiB or GiB", s)
	}
	n, err := strconv.ParseInt(num, 10, 64)
	if err != nil || n > math.MaxInt64/mult {
		return fmt.Errorf("size %q is too large", s)
	}
	if n == 0 {
		return fmt.Errorf("size %q must be greater than zero", s)
	}
	*b = ByteSize(n * mult)
	return nil
}

// String returns the size in the largest unit that represents it exactly,
// for example 64MiB, 1536KiB or 100.
func (b ByteSize) String() string {
	for _, u := range byteUnits {
		if b != 0 && int64(b)%u.size == 0 {
			return strconv.FormatInt(int64(b)/u.size, 10) + u.name
		}
	}
	return strconv.FormatInt(int64(b), 10)
}

// MinOutputSize is the smallest OutputSize: smaller caps would cut almost
// every result or log.
const MinOutputSize = 8 << 10

// OutputSize caps how much of an execute's output (result or logs) goes back
// to the model. It is written like ByteSize and must be at least
// MinOutputSize (8KiB).
type OutputSize int64

// UnmarshalText implements encoding.TextUnmarshaler.
func (o *OutputSize) UnmarshalText(text []byte) error {
	var b ByteSize
	if err := b.UnmarshalText(text); err != nil {
		return err
	}
	if b < MinOutputSize {
		return fmt.Errorf("size %q must be at least %s", text, ByteSize(MinOutputSize))
	}
	*o = OutputSize(b)
	return nil
}

// String implements fmt.Stringer.
func (o OutputSize) String() string { return ByteSize(o).String() }

// PositiveDuration is a time.Duration greater than zero, written in
// time.ParseDuration form such as 30s or 2m.
type PositiveDuration time.Duration

// UnmarshalText implements encoding.TextUnmarshaler.
func (d *PositiveDuration) UnmarshalText(text []byte) error {
	s := string(text)
	if err := checkTrimmed(s); err != nil {
		return err
	}
	v, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("invalid duration %q: want a value such as 30s or 2m", s)
	}
	if v <= 0 {
		return fmt.Errorf("duration %q must be greater than zero", s)
	}
	*d = PositiveDuration(v)
	return nil
}

// D returns d as a time.Duration.
func (d PositiveDuration) D() time.Duration { return time.Duration(d) }

// String implements fmt.Stringer.
func (d PositiveDuration) String() string { return time.Duration(d).String() }

// PositiveInt is an integer greater than zero.
type PositiveInt int

// UnmarshalText implements encoding.TextUnmarshaler.
func (i *PositiveInt) UnmarshalText(text []byte) error {
	s := string(text)
	if err := checkTrimmed(s); err != nil {
		return err
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return fmt.Errorf("invalid integer %q", s)
	}
	if v <= 0 {
		return fmt.Errorf("integer %q must be greater than zero", s)
	}
	*i = PositiveInt(v)
	return nil
}

// String implements fmt.Stringer.
func (i PositiveInt) String() string { return strconv.Itoa(int(i)) }

// AbsPath is a cleaned absolute path. It need not exist. The zero value ("")
// means unset.
type AbsPath string

// UnmarshalText implements encoding.TextUnmarshaler.
func (p *AbsPath) UnmarshalText(text []byte) error {
	s := string(text)
	if err := checkTrimmed(s); err != nil {
		return err
	}
	if !filepath.IsAbs(s) {
		return fmt.Errorf("path %q must be absolute", s)
	}
	*p = AbsPath(filepath.Clean(s))
	return nil
}

// String implements fmt.Stringer.
func (p AbsPath) String() string { return string(p) }

// ExistingDir is an absolute path to a directory that existed when the
// configuration was loaded, stored with symlinks resolved. Code that later
// checks a path against it must still resolve that path itself: the
// directory can change after loading.
type ExistingDir string

// UnmarshalText implements encoding.TextUnmarshaler.
func (d *ExistingDir) UnmarshalText(text []byte) error {
	s := string(text)
	if err := checkTrimmed(s); err != nil {
		return err
	}
	if !filepath.IsAbs(s) {
		return fmt.Errorf("directory %q must be an absolute path", s)
	}
	resolved, err := filepath.EvalSymlinks(s)
	if err != nil {
		return fmt.Errorf("directory %q: %w", s, err)
	}
	fi, err := os.Stat(resolved)
	if err != nil {
		return fmt.Errorf("directory %q: %w", s, err)
	}
	if !fi.IsDir() {
		return fmt.Errorf("%q is not a directory", s)
	}
	*d = ExistingDir(resolved)
	return nil
}

// String implements fmt.Stringer.
func (d ExistingDir) String() string { return string(d) }

// UploadDirs is a list of existing directories, separated by the platform's
// list separator (":" on Unix, ";" on Windows), as in PATH. An empty entry
// is an error.
type UploadDirs []ExistingDir

// UnmarshalText implements encoding.TextUnmarshaler.
func (u *UploadDirs) UnmarshalText(text []byte) error {
	s := string(text)
	if err := checkTrimmed(s); err != nil {
		return err
	}
	var dirs UploadDirs
	for _, entry := range filepath.SplitList(s) {
		if entry == "" {
			return fmt.Errorf("empty entry in directory list %q", s)
		}
		var d ExistingDir
		if err := d.UnmarshalText([]byte(entry)); err != nil {
			return err
		}
		dirs = append(dirs, d)
	}
	*u = dirs
	return nil
}

// String joins the directories with the platform's list separator.
func (u UploadDirs) String() string {
	parts := make([]string, len(u))
	for i, d := range u {
		parts[i] = string(d)
	}
	return strings.Join(parts, string(os.PathListSeparator))
}
