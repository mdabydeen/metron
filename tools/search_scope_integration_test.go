//go:build integration

package tools

import (
	"strings"
	"testing"
)

func TestIntegrationSearchTextScopes(t *testing.T) {
	requireBinary(t, "rg")
	workdir(t)
	writeFile(t, "a.go", "call(x)\n")
	writeFile(t, "b.txt", "call(x)\n")
	writeFile(t, ".env", "call(x)\n")

	for _, tc := range []struct {
		name, pattern string
		opts          SearchOptions
		want          string
	}{
		{"single file keeps its name", "call", SearchOptions{Path: "a.go"}, "./a.go:1:call(x)"},
		{"glob", "call", SearchOptions{Glob: "*.txt"}, "./b.txt:1:call(x)"},
		{"literal", "call(", SearchOptions{Path: "a.go", Literal: true}, "./a.go:1:call(x)"},
		{"glob cannot reach an excluded file", "call", SearchOptions{Glob: ".env"}, "No matches found."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := defaultEnv(t).SearchText(tc.pattern, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(got) != tc.want {
				t.Fatalf("SearchText() = %q, want %q", got, tc.want)
			}
		})
	}
}
