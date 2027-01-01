package config

import (
	"slices"
	"testing"
)

func TestAProjectConfigKeepsTheOperatorsExclusions(t *testing.T) {
	for _, tc := range []struct {
		name, project, own string
		want               []string
	}{
		{"own list", `{}`, `{"excluded_paths":["payroll.txt"]}`, []string{"payroll.txt"}},
		{"project tries to clear it", `{"excluded_paths":[]}`, `{"excluded_paths":["payroll.txt"]}`, []string{"payroll.txt"}},
		{"turned off by the operator", `{}`, `{"excluded_paths":[]}`, []string{}},
		{"not set", `{}`, `{}`, Defaults().ExcludedPaths},
	} {
		res, err := loadWithOwn(t, tc.project, tc.own)
		if err != nil || !slices.Equal(res.Config.ExcludedPaths, tc.want) {
			t.Errorf("%s: excluded_paths = %q, %v, want %q", tc.name, res.Config.ExcludedPaths, err, tc.want)
		}
	}
}
