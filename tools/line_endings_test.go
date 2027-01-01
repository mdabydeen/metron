package tools

import (
	"os"
	"strings"
	"testing"
)

const (
	lfText    = "one\ntwo\nthree\n"
	crlfText  = "one\r\ntwo\r\nthree\r\n"
	mixedText = "one\r\ntwo\nthree\r\n"
	twoDiff   = "--- a/f.txt\n+++ b/f.txt\n@@ -1,3 +1,4 @@\n one\n-two\n+2a\n+2b\n three\n"
)

func TestEditFileKeepsLineEndings(t *testing.T) {
	for name, tc := range map[string]struct{ file, search, replace, want string }{
		"LF":              {lfText, "two", "2a\n2b", "one\n2a\n2b\nthree\n"},
		"CRLF":            {crlfText, "two", "2a\n2b", "one\r\n2a\r\n2b\r\nthree\r\n"},
		"CRLF, two lines": {crlfText, "one\ntwo", "1", "1\r\nthree\r\n"},
		"CRLF, quoted so": {crlfText, "one\r\ntwo\r\n", "1\r\n", "1\r\nthree\r\n"},
		"mixed":           {mixedText, "two", "2", "one\r\n2\nthree\r\n"},
	} {
		workdir(t)
		writeFile(t, "f.txt", tc.file)
		got := defaultEnv(t).EditFile("f.txt", tc.search, tc.replace)
		if b, err := os.ReadFile("f.txt"); err != nil || string(b) != tc.want {
			t.Errorf("%s: file = %q, %v, want %q (%s)", name, b, err, tc.want, got)
		}
		if strings.Contains(got, "\r") && name != "mixed" {
			t.Errorf("%s: the preview has a CR: %q", name, got)
		}
	}
}

func TestApplyPatchKeepsLineEndings(t *testing.T) {
	for _, autocrlf := range []string{"true", "false"} {
		for name, tc := range map[string]struct{ file, diff, want string }{
			"LF":                  {lfText, twoDiff, "one\n2a\n2b\nthree\n"},
			"CRLF":                {crlfText, twoDiff, "one\r\n2a\r\n2b\r\nthree\r\n"},
			"CRLF and its diff":   {crlfText, strings.ReplaceAll(strings.Replace(twoDiff, "@@\n", "@@\x00", 1), "\n", "\r\n"), "one\r\n2a\r\n2b\r\nthree\r\n"},
			"mixed is left alone": {mixedText, twoDiff, mixedText},
		} {
			gitRepo(t)
			t.Setenv("GIT_CONFIG_COUNT", "1")
			t.Setenv("GIT_CONFIG_KEY_0", "core.autocrlf")
			t.Setenv("GIT_CONFIG_VALUE_0", autocrlf)
			writeFile(t, "f.txt", tc.file)
			got, err := defaultEnv(t).ApplyPatch(strings.ReplaceAll(tc.diff, "\x00", "\n"))
			if b, readErr := os.ReadFile("f.txt"); err != nil || readErr != nil || string(b) != tc.want {
				t.Errorf("autocrlf=%s, %s: file = %q, want %q (%s, %v)", autocrlf, name, b, tc.want, got, err)
			}
		}
	}
}

func TestAllCRLFNeedsEveryFileToAgree(t *testing.T) {
	workdir(t)
	writeFile(t, "lf", lfText)
	writeFile(t, "crlf", crlfText)
	if err := os.Mkdir("dir", 0o700); err != nil {
		t.Fatal(err)
	}
	env := defaultEnv(t)
	for paths, want := range map[string]bool{
		"crlf": true, "crlf new": true, "new": false, "crlf lf": false, "crlf ../out": false, "crlf dir": false,
	} {
		if got := env.allCRLF(strings.Fields(paths)); got != want {
			t.Errorf("allCRLF(%q) = %v, want %v", paths, got, want)
		}
	}
}
