package tools

import (
	"strings"
	"testing"
)

func TestRepoMapLeavesOutExcludedFiles(t *testing.T) {
	workdir(t)
	shimDir(t, nil)
	writeFile(t, "widget.go", "package p\n\nfunc MakeWidget() {}\n")
	writeFile(t, "private.go", "package p\n\nfunc Secret() {}\n")
	env := defaultEnv(t)
	env.ExcludedPaths = []string{"private.go"}

	got := env.RepoMap(400)

	if !strings.Contains(got, "MakeWidget") || strings.Contains(got, "private.go") {
		t.Fatalf("RepoMap() = %q, want widget.go only", got)
	}
}
