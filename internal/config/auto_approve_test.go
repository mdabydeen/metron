package config

import (
	"strings"
	"testing"
)

func TestOnlyTheOperatorMayAutoApproveCommands(t *testing.T) {
	t.Setenv("METRON_ALLOW_PROJECT_COMMANDS", "1")
	for _, asProject := range []bool{true, false} {
		res, err := loadProvider(t, asProject, `{"auto_approve_commands":true}`)
		if err != nil {
			t.Fatal(err)
		}
		if res.Config.AutoApproveCommands == asProject {
			t.Errorf("project=%v: auto_approve_commands = %v", asProject, res.Config.AutoApproveCommands)
		}
		if !strings.Contains(strings.Join(res.Warnings, "\n"), "auto_approve_commands") {
			t.Errorf("project=%v: warnings = %q, want it mentioned", asProject, res.Warnings)
		}
	}
}
