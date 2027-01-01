package config

import (
	"encoding/json"
	"slices"
)

// Budget profiles: starting points for the budgets, by the size of model they
// suit. The numbers are reasoned, not measured.
const (
	ProfileTight    = "tight"    // a small model with a small context window
	ProfileStandard = "standard" // the defaults
	ProfileRoomy    = "roomy"    // a large model with memory to spare
)

var budgetProfiles = []string{ProfileTight, ProfileStandard, ProfileRoomy}

// profileDefaults returns the defaults for the profile a config file names, so
// that the file's own settings still win over it. A name that is not known is
// left for Validate to report.
func profileDefaults(file []byte) Config {
	cfg := Defaults()
	var named struct {
		Profile string `json:"profile"`
	}
	if json.Unmarshal(file, &named) != nil || !slices.Contains(budgetProfiles, named.Profile) {
		return cfg
	}
	cfg.Profile = named.Profile
	switch named.Profile {
	case ProfileTight:
		cfg.NumCtx, cfg.MaxHistoryMessages, cfg.CompactThreshold = 8192, 30, 300
		cfg.MaxSliceLines, cfg.MaxLineChars = 60, 300
		cfg.SearchMaxMatches, cfg.SearchMaxPerFile, cfg.ListMaxEntries = 6, 1, 40
	case ProfileRoomy:
		cfg.NumCtx, cfg.MaxHistoryMessages, cfg.MaxTurns = 32768, 80, 12
		cfg.MaxSliceLines, cfg.MaxLineChars = 200, 800
		cfg.SearchMaxMatches, cfg.SearchMaxPerFile, cfg.ListMaxEntries = 20, 3, 100
		cfg.RepoMapTokens = 600
	}
	return cfg
}
