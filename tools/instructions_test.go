package tools

import (
	"os"
	"strings"
	"testing"
)

func TestReadInstructions(t *testing.T) {
	workdir(t)
	writeFile(t, "METRON.md", "\nUse tabs.\n")
	writeFile(t, "long.md", strings.Repeat("x", 500))
	writeFile(t, ".env", "SECRET=1\n")
	if err := os.Mkdir("dir", 0o755); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		path    string
		limit   int
		want    string
		wantErr bool
	}{
		"read and trimmed": {"METRON.md", 100, "Use tabs.", false},
		"missing":          {"absent.md", 100, "", false},
		"turned off":       {"METRON.md", 0, "", false},
		"no file named":    {"", 100, "", false},
		"outside":          {"../METRON.md", 100, "", true},
		"excluded":         {".env", 100, "", true},
		"a directory":      {"dir", 100, "", true},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := defaultEnv(t).ReadInstructions(tc.path, tc.limit)
			if got != tc.want || (err != nil) != tc.wantErr {
				t.Fatalf("ReadInstructions() = %q, %v", got, err)
			}
		})
	}

	got, err := defaultEnv(t).ReadInstructions("long.md", 100)
	if err != nil || len(got) > 100 || !strings.Contains(got, "truncated") {
		t.Errorf("long file = %q, %v, want it cut and marked", got, err)
	}
}
