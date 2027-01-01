package config

import (
	"strings"
	"testing"
)

func TestOnlyTheOperatorMayTurnOnStatistics(t *testing.T) {
	for _, asProject := range []bool{true, false} {
		res, err := loadProvider(t, asProject, `{"save_stats":true}`)
		if err != nil {
			t.Fatal(err)
		}
		warned := strings.Contains(strings.Join(res.Warnings, "\n"), "save_stats")
		if res.Config.SaveStats == asProject || warned != asProject {
			t.Errorf("project=%v: save_stats %v, warnings %q", asProject, res.Config.SaveStats, res.Warnings)
		}
	}
}
