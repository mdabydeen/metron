package config

import (
	"strings"
	"testing"
)

const checkedConfig = `{"allowed_commands":["go test"],"verification_commands":["go test ./..."]}`

func TestVerificationCommandsAreTheOperatorsToSet(t *testing.T) {
	for name, tc := range map[string]struct {
		asProject bool
		optIn     string
		want      int
	}{
		"operator":               {false, "", 1},
		"project":                {true, "", 0},
		"project with an opt-in": {true, "1", 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("METRON_ALLOW_PROJECT_COMMANDS", tc.optIn)
			res, err := loadProvider(t, tc.asProject, checkedConfig)
			if err != nil {
				t.Fatal(err)
			}
			if got := len(res.Config.VerificationCommands); got != tc.want {
				t.Errorf("%d verification commands, want %d", got, tc.want)
			}
			warned := strings.Contains(strings.Join(res.Warnings, "\n"), "requested verification_commands")
			if warned != (tc.want == 0) {
				t.Errorf("warnings = %q", res.Warnings)
			}
		})
	}
}

func TestVerificationSettingsAreValidated(t *testing.T) {
	for _, command := range []string{"", "go vet ./...", "go test ./...\nrm x"} {
		cfg := Defaults()
		cfg.AllowedCommands = []string{"go test"}
		cfg.VerificationCommands = []string{command}
		if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "verification_commands") {
			t.Errorf("Validate() with %q = %v, want it refused", command, err)
		}
	}
	cfg := Defaults()
	cfg.MaxRepairAttempts = -1
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "max_repair_attempts") {
		t.Errorf("Validate() = %v, want max_repair_attempts refused", err)
	}
}
