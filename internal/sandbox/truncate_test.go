package sandbox

import (
	"errors"
	"strings"
	"testing"
)

func TestTruncate(t *testing.T) {
	long := strings.Repeat("x", 100)
	cases := []struct {
		name      string
		in        string
		max       int
		want      string
		truncated bool
	}{
		{
			name: "fits unchanged",
			in:   `{"b":1,"a":[1,2,3]}`,
			max:  100,
			want: `{"b":1,"a":[1,2,3]}`,
		},
		{
			name:      "array cut with a marker",
			in:        `[0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19]`,
			max:       40,
			want:      `[0,1,2,3,4,5,6,{"…":"13 more items"}]`,
			truncated: true,
		},
		{
			name:      "long string trimmed",
			in:        `{"a":"` + long + `"}`,
			max:       30,
			want:      `{"a":"` + long[:16] + `…"}`,
			truncated: true,
		},
		{
			name:      "strings are cut by characters, not bytes",
			in:        `["` + strings.Repeat("é", 40) + `"]`,
			max:       40,
			want:      `["` + strings.Repeat("é", 16) + `…"]`,
			truncated: true,
		},
		{
			name:      "the same cap applies at every depth and keys keep their order",
			in:        `{"z":[1,2,3,4,5,6,7,8,9,10,11,12],"a":{"c":[13,14,15,16,17,18,19,20,21,22,23,24]}}`,
			max:       75,
			want:      `{"z":[1,{"…":"11 more items"}],"a":{"c":[13,{"…":"11 more items"}]}}`,
			truncated: true,
		},
		{
			name: "no HTML escaping",
			in:   `{"a":"<b>&"}`,
			max:  100,
			want: `{"a":"<b>&"}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, truncated, err := Truncate([]byte(tc.in), tc.max)
			if err != nil {
				t.Fatalf("Truncate() error = %v", err)
			}
			if string(got) != tc.want || truncated != tc.truncated {
				t.Errorf("Truncate() = %s, %v; want %s, %v", got, truncated, tc.want, tc.truncated)
			}
			if len(got) > tc.max {
				t.Errorf("Truncate() returned %d bytes, over the cap of %d", len(got), tc.max)
			}
		})
	}
}

func TestTruncateTooLarge(t *testing.T) {
	var b strings.Builder
	b.WriteString("{")
	for i := range 30 {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`"k` + strings.Repeat("x", i) + `":1`)
	}
	b.WriteString("}")
	_, _, err := Truncate([]byte(b.String()), 50)
	if !errors.Is(err, ErrResultTooLarge) {
		t.Fatalf("Truncate() error = %v, want ErrResultTooLarge", err)
	}
}
