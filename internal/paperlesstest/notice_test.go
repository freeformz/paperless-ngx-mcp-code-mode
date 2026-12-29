package paperlesstest_test

import (
	"os"
	"strings"
	"testing"

	"github.com/freeformz/paperless-ngx-mcp-code-mode/internal/paperlesstest"
)

// The schema fixture is paperless-ngx material, so its notice must name the release it comes from.
func TestFixtureNoticeNamesImage(t *testing.T) {
	notice, err := os.ReadFile("../../testdata/NOTICE.md")
	if err != nil {
		t.Fatal(err)
	}
	_, version, _ := strings.Cut(paperlesstest.Image, ":")
	for _, want := range []string{paperlesstest.Image, "`v" + version + "`"} {
		if !strings.Contains(string(notice), want) {
			t.Errorf("testdata/NOTICE.md doesn't name %s", want)
		}
	}
}
