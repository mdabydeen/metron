package config

import (
	"strings"
	"testing"
)

func TestAProjectCannotSaveInputHistory(t *testing.T) {
	for _, asProject := range []bool{true, false} {
		res, err := loadProvider(t, asProject, `{"save_input_history":true}`)
		if err != nil {
			t.Fatal(err)
		}
		warned := strings.Contains(strings.Join(res.Warnings, "\n"), "save_input_history")
		if res.Config.SaveInputHistory == asProject || warned != asProject {
			t.Errorf("project=%v: save_input_history %v, warnings %q", asProject, res.Config.SaveInputHistory, res.Warnings)
		}
	}
}
