package agent

import "testing"

func TestReportDescribesTheLastStep(t *testing.T) {
	a, _, _ := checkedAgent(t, 1, edit("", "bad\n"), answer("done"), edit("bad", "good"), answer("fixed"))
	if _, err := a.Step(t.Context(), "write it"); err != nil {
		t.Fatal(err)
	}

	r := a.Report()
	if len(r.Tools) != 2 || r.Tools[0].Output == "" || r.RepairAttempts != 1 {
		t.Errorf("report = %+v", r)
	}
	if len(r.Checks) != 1 || r.Checks[0].Status != "passed" {
		t.Errorf("checks = %+v, want the last round", r.Checks)
	}
	if len(r.FilesChanged) != 1 || r.FilesChanged[0] != "a.txt" {
		t.Errorf("files = %v", r.FilesChanged)
	}

	if _, err := a.Step(t.Context(), "thanks"); err != nil {
		t.Fatal(err)
	}
	if r := a.Report(); len(r.Tools)+len(r.Checks)+len(r.FilesChanged)+r.RepairAttempts != 0 {
		t.Errorf("report after an idle step = %+v", r)
	}
}

func TestReportIncludesFailedAndSkippedChecks(t *testing.T) {
	a, _, _ := checkedAgent(t, 0, edit("", "bad\n"), answer("done"))
	if _, err := a.Step(t.Context(), "write it"); err == nil {
		t.Fatal("Step() = nil error, want the failed check")
	}
	if c := a.Report().Checks; len(c) != 1 || c[0].Status != "failed" || c[0].Output == "" {
		t.Errorf("checks = %+v, want the failure and its output", c)
	}

	a, _, _ = checkedAgent(t, 0, edit("", "bad\n"), answer("done"))
	a.opts.Approve = func(kind, _ string) bool { return kind == "patch" }
	if _, err := a.Step(t.Context(), "write it"); err != nil {
		t.Fatal(err)
	}
	if c := a.Report().Checks; len(c) != 1 || c[0].Status != "skipped" {
		t.Errorf("checks = %+v, want it marked skipped", c)
	}
}

func TestOnToolSeesEachCall(t *testing.T) {
	a, _, _ := checkedAgent(t, 1, edit("", "good\n"), answer("done"))
	var seen []string
	a.opts.OnTool = func(run ToolRun) { seen = append(seen, run.Name) }
	if _, err := a.Step(t.Context(), "write it"); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || seen[0] != "edit_file" {
		t.Fatalf("OnTool saw %v", seen)
	}
}
