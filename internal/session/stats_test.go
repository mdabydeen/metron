package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func statsPath(s Store) string { return filepath.Join(s.Root, Dir, "sessions", statsFile) }

func TestRunsAreRecordedAndCleared(t *testing.T) {
	s := Store{Root: t.TempDir()}
	if runs, err := s.Runs(); runs != nil || err != nil {
		t.Fatalf("Runs() = %v, %v before any", runs, err)
	}
	for _, model := range []string{"a", "b"} {
		if err := s.RecordRun(Run{Started: time.Now(), Model: model, OK: true}); err != nil {
			t.Fatal(err)
		}
	}
	if runs, err := s.Runs(); err != nil || len(runs) != 2 || runs[1].Model != "b" {
		t.Fatalf("Runs() = %+v, %v", runs, err)
	}
	if ids, err := s.List(); err != nil || len(ids) != 0 {
		t.Errorf("List() = %v, %v, want statistics kept out of the sessions", ids, err)
	}
	if info, err := os.Stat(statsPath(s)); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("stats file = %v, %v, want it private", info, err)
	}
	for range 2 {
		if err := s.ClearRuns(); err != nil {
			t.Fatal(err)
		}
	}
	if runs, _ := s.Runs(); len(runs) != 0 {
		t.Errorf("%d runs left after clearing", len(runs))
	}
}

func TestATornLineIsSkipped(t *testing.T) {
	s := Store{Root: t.TempDir()}
	if err := s.RecordRun(Run{Model: "a"}); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(statsPath(s), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"model":"cut`)
	_ = f.Close()
	if runs, err := s.Runs(); err != nil || len(runs) != 1 {
		t.Fatalf("Runs() = %v, %v, want the whole line only", runs, err)
	}
}

func TestStatisticsStayBounded(t *testing.T) {
	s := Store{Root: t.TempDir()}
	if err := s.RecordRun(Run{Model: "first"}); err != nil {
		t.Fatal(err)
	}
	old := strings.Repeat(`{"model":"old"}`+"\n", maxStatsBytes/16+1)
	if err := os.WriteFile(statsPath(s), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordRun(Run{Model: "new"}); err != nil {
		t.Fatal(err)
	}
	runs, err := s.Runs()
	if err != nil || len(runs) > maxStatsBytes/16*3/4 || runs[len(runs)-1].Model != "new" {
		t.Fatalf("%d runs kept, %v", len(runs), err)
	}
}

func TestStatisticsRefuseAnUnusableStore(t *testing.T) {
	sessions := filepath.Join(Dir, "sessions")
	for name, prepare := range map[string]func(root string) error{
		"linked directory": func(root string) error { return os.Symlink(t.TempDir(), filepath.Join(root, Dir)) },
		"linked file": func(root string) error {
			if err := os.MkdirAll(filepath.Join(root, sessions), 0o700); err != nil {
				return err
			}
			return os.Symlink("elsewhere", filepath.Join(root, sessions, statsFile))
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := Store{Root: t.TempDir()}
			if err := prepare(s.Root); err != nil {
				t.Fatal(err)
			}
			if err := s.RecordRun(Run{}); err == nil {
				t.Error("RecordRun() = nil error")
			}
			if _, err := s.Runs(); err == nil {
				t.Error("Runs() = nil error")
			}
		})
	}
	if err := (Store{Root: filepath.Join(t.TempDir(), "file\x00")}).ClearRuns(); err == nil {
		t.Error("ClearRuns() = nil error on an impossible path")
	}
}

func TestSummarize(t *testing.T) {
	got := Summarize([]Run{
		{Model: "b", Ms: 10, OK: true, PromptTokens: 5, GeneratedTokens: 1, Checks: "passed"},
		{Model: "a", Ms: 7},
		{Model: "b", Ms: 40, PromptTokens: 6, GeneratedTokens: 2, Checks: "failed"},
		{Model: "b", Ms: 20, OK: true},
		{Model: "b", Ms: 30, OK: true},
	})
	want := Summary{Model: "b", Requests: 4, OK: 3, ChecksPassed: 1, ChecksFailed: 1, PromptTokens: 11, GeneratedTokens: 3, Median: 25 * time.Millisecond}
	if len(got) != 2 || got[0].Model != "a" || got[0].Median != 7*time.Millisecond || got[1] != want {
		t.Fatalf("Summarize() = %+v", got)
	}
}

func TestRecordRunReportsFailures(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores permissions")
	}
	big := strings.Repeat("{}\n", maxStatsBytes/3+1)
	for name, tc := range map[string]struct {
		contents          string
		fileMode, dirMode os.FileMode
		run               Run
	}{
		"unreadable file":         {"", 0o200, 0o700, Run{}},
		"read-only file":          {"", 0o400, 0o700, Run{}},
		"trimming is blocked":     {big, 0o600, 0o500, Run{}},
		"a time JSON cannot hold": {"", 0o600, 0o700, Run{Started: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}},
	} {
		t.Run(name, func(t *testing.T) {
			s := Store{Root: t.TempDir()}
			if err := s.RecordRun(Run{}); err != nil {
				t.Fatal(err)
			}
			path := statsPath(s)
			if err := os.WriteFile(path, []byte(tc.contents), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, tc.fileMode); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(filepath.Dir(path), tc.dirMode); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(filepath.Dir(path), 0o700) })
			if err := s.RecordRun(tc.run); err == nil {
				t.Error("RecordRun() = nil error")
			}
		})
	}
}

func TestPrepareHidesTheStateDirectoryFromGit(t *testing.T) {
	root := t.TempDir()
	if err := Prepare(root); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(root, Dir, ".gitignore")); err != nil || string(b) != "*\n" {
		t.Fatalf(".gitignore = %q, %v", b, err)
	}
}
