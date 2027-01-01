package tools

import (
	"path/filepath"
	"testing"
)

func TestRelativePath(t *testing.T) {
	workdir(t)
	env := defaultEnv(t)
	for path, want := range map[string]string{
		"a/b.go":                        "a/b.go",
		"./a/../b.go":                   "b.go",
		filepath.Join(env.Root, "c.go"): "c.go",
		".":                             ".",
		"../out.go":                     "",
		".env":                          "",
	} {
		if got, err := env.RelativePath(path); got != want || (err != nil) != (want == "") {
			t.Errorf("RelativePath(%q) = %q, %v, want %q", path, got, err, want)
		}
	}
}
