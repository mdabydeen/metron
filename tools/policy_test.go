package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPolicyPreventsDirectReadWriteAndAliasAccess(t *testing.T) {
	env := editEnv(t, "public.go", "package p\n")
	writeFile(t, filepath.Join(env.Root, ".env"), "SECRET=private\n")
	if _, err := env.ViewSlice(".env", 1, 2); err == nil {
		t.Fatal("secret read allowed")
	}
	if got := env.EditFile(".env", "SECRET=private", "SECRET=changed"); !strings.Contains(got, "excluded") {
		t.Fatal(got)
	}
	if err := os.Symlink(".env", filepath.Join(env.Root, "alias.go")); err != nil {
		t.Fatal(err)
	}
	if _, err := env.ViewSlice("alias.go", 1, 2); err == nil {
		t.Fatal("alias bypass")
	}
	if err := os.Symlink("public.go", filepath.Join(env.Root, "private.key")); err != nil {
		t.Fatal(err)
	}
	if _, err := env.ViewSlice("private.key", 1, 2); err == nil {
		t.Fatal("lexical policy bypass")
	}
}

func TestPolicyFiltersDiscoveryAndSymbols(t *testing.T) {
	workdir(t)
	env := NewEnv(DefaultBudgets())
	env.ExcludedPaths = []string{"private/**"}
	if err := os.Mkdir(filepath.Join(env.Root, "private"), 0700); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(env.Root, "private", "secret.go"), "package p\nfunc Secret() {}\n")
	writeFile(t, filepath.Join(env.Root, "public.go"), "package p\nfunc Public() {}\n")
	shimDir(t, map[string]string{"rg": "case \"$1\" in --files) printf 'private/secret.go\\npublic.go\\n';; *) printf './private/secret.go:2:SECRET\\n./public.go:2:Public\\n';; esac\n"})
	list, err := env.ListFiles("")
	if err != nil || strings.Contains(list, "secret") || !strings.Contains(list, "public.go") {
		t.Fatal(list, err)
	}
	found, err := env.SearchText(".")
	if err != nil || strings.Contains(found, "SECRET") || !strings.Contains(found, "Public") {
		t.Fatal(found, err)
	}
	writeFile(t, env.tagsFile(), "Secret\tprivate/secret.go\t/^func Secret/;\"\tline:2\n")
	found, err = env.FindSymbol("Secret")
	if err != nil || !strings.Contains(found, "not found") {
		t.Fatal(found, err)
	}
}

func TestPolicyReportsNothingWhenEveryResultIsExcluded(t *testing.T) {
	env := editEnv(t, "a.go", "x\n")
	shimDir(t, map[string]string{"rg": "case \"$1\" in --files) echo .env;; *) echo './.env:1:SECRET';; esac\n"})

	if got, err := env.ListFiles(""); err != nil || got != "No files found." {
		t.Errorf("ListFiles() = %q, %v, want nothing listed", got, err)
	}
	if got, err := env.SearchText("SECRET"); err != nil || got != "No matches found." {
		t.Errorf("SearchText() = %q, %v, want nothing matched", got, err)
	}
}

func TestEmptyExclusionsTurnOffTheDefaults(t *testing.T) {
	env := editEnv(t, ".env", "MODE=dev\n")
	env.ExcludedPaths = []string{}

	if got, err := env.ViewSlice(".env", 1, 1); err != nil || !strings.Contains(got, "MODE=dev") {
		t.Fatalf("ViewSlice() = %q, %v, want the operator's override honoured", got, err)
	}
}
