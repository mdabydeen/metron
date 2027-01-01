package main

import (
	"os"
	"strings"
	"testing"
)

func TestStartupSaysWhenProjectInstructionsAreUsed(t *testing.T) {
	for name, tc := range map[string]struct {
		setup func() error
		want  string
	}{
		"used":     {func() error { return os.WriteFile("METRON.md", []byte("Use tabs."), 0o644) }, "using project instructions from METRON.md (9 bytes"},
		"unusable": {func() error { return os.Mkdir("METRON.md", 0o755) }, "warning: METRON.md not used"},
	} {
		t.Run(name, func(t *testing.T) {
			patchingServer(t)
			if err := tc.setup(); err != nil {
				t.Fatal(err)
			}
			if _, _, errOut := runJSON(t, "-p", "go"); !strings.Contains(errOut.String(), tc.want) {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.want)
			}
		})
	}
}
