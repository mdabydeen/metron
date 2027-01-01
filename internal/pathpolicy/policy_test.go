package pathpolicy

import (
	"strings"
	"testing"
)

func TestRulesAndProtectedState(t *testing.T) {
	p := Policy{}
	for _, name := range []string{".env", "sub/.ENV.production", "keys/server.pem", "a/server.KEY", "credentials.json", ".ssh/id_rsa", ".aws/config", ".git/config", ".METRON/sessions/1", ".tags"} {
		if !p.Denied(name) {
			t.Errorf("allowed %s", name)
		}
	}
	if p.Denied("src/main.go") {
		t.Fatal("ordinary source excluded")
	}
	empty := Policy{Patterns: []string{}}
	if empty.Denied(".env") || !empty.Denied(".git/config") {
		t.Fatal("explicit override or immutable boundary broken")
	}
	args := strings.Join(p.RGArgs(), " ")
	if !strings.Contains(args, "--iglob=!.env") {
		t.Fatal(args)
	}
}

func TestScopedRecursiveGlobs(t *testing.T) {
	p := Policy{Patterns: []string{"private/**", "**/tokens/*.json", "cache/", "src/[ab].go"}}
	for _, name := range []string{"private/secret.go", "private", "tokens/a.json", "x/y/tokens/a.json", "cache/nested/a", "src/a.go"} {
		if !p.Denied(name) {
			t.Errorf("allowed %q", name)
		}
	}
	for _, name := range []string{"public/secret.go", "src/c.go", "tokens/a.txt", "x/private/file"} {
		if p.Denied(name) {
			t.Errorf("unexpected exclusion %q", name)
		}
	}
	if err := Validate(p.Patterns); err != nil {
		t.Fatal(err)
	}
	for _, patterns := range [][]string{{""}, {"!secret"}, {"../secret"}, {"/abs"}, {"["}, {"a\n"}, {"a\\b"}, {strings.Repeat("x", 513)}, make([]string, 129)} {
		if Validate(patterns) == nil {
			t.Fatalf("accepted %q", patterns)
		}
	}
	if match([]string{"x"}, nil) {
		t.Fatal("matched empty path")
	}
}
