package config

import (
	"strings"
	"testing"
)

func TestBudgetProfiles(t *testing.T) {
	standard := Defaults()
	for name, tc := range map[string]struct {
		body          string
		numCtx, slice int
	}{
		"none named":             {`{}`, standard.NumCtx, standard.MaxSliceLines},
		"standard":               {`{"profile":"standard"}`, standard.NumCtx, standard.MaxSliceLines},
		"tight":                  {`{"profile":"tight"}`, 8192, 60},
		"roomy":                  {`{"profile":"roomy"}`, 32768, 200},
		"own settings still win": {`{"num_ctx":12000,"profile":"tight"}`, 12000, 60},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := loadProvider(t, true, tc.body)
			if err != nil {
				t.Fatal(err)
			}
			if c := res.Config; c.NumCtx != tc.numCtx || c.MaxSliceLines != tc.slice {
				t.Errorf("num_ctx %d, max_slice_lines %d, want %d and %d", c.NumCtx, c.MaxSliceLines, tc.numCtx, tc.slice)
			}
		})
	}
}

func TestProfilesDifferInTheRightDirection(t *testing.T) {
	tight, standard, roomy := profileDefaults([]byte(`{"profile":"tight"}`)), Defaults(), profileDefaults([]byte(`{"profile":"roomy"}`))
	budgets := func(c Config) []int {
		return []int{c.NumCtx, c.MaxHistoryMessages, c.MaxSliceLines, c.MaxLineChars, c.SearchMaxMatches, c.SearchMaxPerFile, c.ListMaxEntries}
	}
	for i, mid := range budgets(standard) {
		if budgets(tight)[i] > mid || budgets(roomy)[i] < mid {
			t.Errorf("budget %d: tight %d, standard %d, roomy %d", i, budgets(tight)[i], mid, budgets(roomy)[i])
		}
	}
}

func TestAnUnknownProfileIsRefused(t *testing.T) {
	if _, err := loadProvider(t, true, `{"profile":"huge"}`); err == nil || !strings.Contains(err.Error(), "tight, standard, roomy") {
		t.Fatalf("error = %v, want the valid names", err)
	}
}
