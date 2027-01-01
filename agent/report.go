package agent

// Report is what the most recent Step did, as metron saw it rather than as the
// model described it.
type Report struct {
	Tools          []ToolRun `json:"tools"`
	Checks         []Check   `json:"checks"`
	RepairAttempts int       `json:"repair_attempts"`
	FilesChanged   []string  `json:"files_changed"`
}

// ToolRun is one tool call and the result the model was given.
type ToolRun struct {
	Name   string `json:"name"`
	Ms     int64  `json:"ms"`
	Output string `json:"output"`
}

// Check is one verification command. Status is passed, failed or skipped.
type Check struct {
	Command string `json:"command"`
	Status  string `json:"status"`
	Output  string `json:"output"`
}

// Report describes the most recent Step. Checks holds the last round only.
func (a *Agent) Report() Report {
	report := a.report
	report.FilesChanged = a.opts.Env.ChangedFiles()
	return report
}
