package tools

import (
	"os"
	"strings"
	"testing"
)

// excludedRepo is a git repository where a/secret.txt is off limits.
func excludedRepo(t *testing.T) Env {
	t.Helper()
	gitRepo(t)
	if err := os.Mkdir("a", 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, "a/secret.txt", "old\n")
	env := defaultEnv(t)
	env.ExcludedPaths = []string{"a/secret.txt"}
	return env
}

func TestApplyPatchChecksThePathGitWillWrite(t *testing.T) {
	for name, diff := range map[string]string{
		"unusual prefix": "--- zzz/a/secret.txt\n+++ zzz/a/secret.txt\n@@ -1 +1 @@\n-old\n+new\n",
		"rename away": "diff --git zzz/a/secret.txt zzz/open.txt\nsimilarity index 100%\n" +
			"rename from a/secret.txt\nrename to open.txt\n",
		"copy out": "diff --git zzz/a/secret.txt zzz/open.txt\nsimilarity index 100%\n" +
			"copy from a/secret.txt\ncopy to open.txt\n",
	} {
		t.Run(name, func(t *testing.T) {
			env := excludedRepo(t)
			got, err := env.ApplyPatch(diff)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got, "excluded") {
				t.Errorf("ApplyPatch() = %q, want the excluded file refused", got)
			}
			if b, _ := os.ReadFile("a/secret.txt"); string(b) != "old\n" {
				t.Errorf("the excluded file now holds %q", b)
			}
			if fileExists("open.txt") {
				t.Error("the excluded file was copied out")
			}
		})
	}
}

func TestApplyPatchAcceptsAMissingFinalNewline(t *testing.T) {
	gitRepo(t)
	got, err := defaultEnv(t).ApplyPatch(strings.TrimSuffix(goodDiff, "\n"))
	if err != nil || !strings.Contains(got, "successfully") {
		t.Fatalf("ApplyPatch() = %q, %v", got, err)
	}
	if b, _ := os.ReadFile("target.txt"); string(b) != "alpha\nBETA\ngamma\n" {
		t.Fatalf("target.txt = %q", b)
	}
}

func TestApplyPatchStopsWhenGitCannotListItsFiles(t *testing.T) {
	workdir(t)
	shimDir(t, map[string]string{"git": "case \"$*\" in *--numstat*) exit 1;; esac\nexit 0\n"})
	got, err := defaultEnv(t).ApplyPatch(goodDiff)
	if err != nil || !strings.Contains(got, "could not list") {
		t.Fatalf("ApplyPatch() = %q, %v, want the patch rejected", got, err)
	}
}
