package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// argvShim makes rg print the arguments it was given.
func argvShim(t *testing.T) {
	t.Helper()
	shimDir(t, map[string]string{"rg": "printf '%s ' \"$@\"\n"})
}

func TestSearchTextPassesItsScopeToRipgrep(t *testing.T) {
	dir := workdir(t)
	if err := os.Mkdir(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	argvShim(t)

	got, err := defaultEnv(t).SearchText("[x]", SearchOptions{Path: "src", Glob: "*.go", Literal: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"--fixed-strings", "--glob=*.go", "-- [x] ./src"} {
		if !strings.Contains(got, want) {
			t.Errorf("rg ran with %q, want %q", got, want)
		}
	}
}

func TestSearchTextRefusesAPathOutsideTheProject(t *testing.T) {
	workdir(t)
	argvShim(t)
	if got, err := defaultEnv(t).SearchText("x", SearchOptions{Path: "../.."}); err == nil {
		t.Fatalf("SearchText() = %q, want the path refused", got)
	}
}
