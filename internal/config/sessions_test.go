package config

import (
	"strings"
	"testing"
)

func TestOnlyTheOperatorMayTurnOnSessionSaving(t *testing.T) {
	res, err := loadProvider(t, true, `{"save_sessions":true}`)
	if err != nil {
		t.Fatal(err)
	}
	if res.Config.SaveSessions || !strings.Contains(strings.Join(res.Warnings, " "), "save_sessions") {
		t.Fatalf("SaveSessions = %v, warnings = %q; want it refused with a warning", res.Config.SaveSessions, res.Warnings)
	}

	res, err = loadProvider(t, false, `{"save_sessions":true}`)
	if err != nil || !res.Config.SaveSessions {
		t.Fatalf("SaveSessions = %v, %v; want the operator's setting kept", res.Config.SaveSessions, err)
	}
}

func TestValidateBoundsSessionAge(t *testing.T) {
	for _, days := range []int{0, maxSessionAgeDays + 1} {
		cfg := Defaults()
		cfg.SessionMaxAgeDays = days
		if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "session_max_age_days") {
			t.Errorf("Validate() with %d days = %v, want it refused", days, err)
		}
	}
}
