package paperless

import (
	"testing"
	"time"
)

func TestScrubJSON(t *testing.T) {
	c := newClient(t, "http://example.invalid", time.Second)
	// JSON without the token is returned byte for byte, escapes and all.
	const keep = `{"z": 12345678901234567890, "a": 1.50e+3, "s": "\u003c\/ \ud800 é", "n": [null, true, ""]}`
	got, err := c.ScrubJSON([]byte(keep))
	if err != nil || string(got) != keep {
		t.Errorf("ScrubJSON() = %s, %v, want it unchanged", got, err)
	}
	// The token plain and escaped, as a key and a value.
	in := `{"` + testToken + `": 1.50, "a":["x s3cr\u0065t-token\u002dvalue y", false, null], "n": 9007199254740993}`
	want := `{"[REDACTED]":1.50,"a":["x [REDACTED] y",false,null],"n":9007199254740993}`
	if got, err = c.ScrubJSON([]byte(in)); err != nil || string(got) != want {
		t.Errorf("ScrubJSON() = %s, %v, want %s", got, err, want)
	}
	for _, bad := range []string{`{"a":"`, `{} {}`} {
		if _, err := c.ScrubJSON([]byte(bad)); err == nil {
			t.Errorf("ScrubJSON(%q) succeeded", bad)
		}
	}
}
