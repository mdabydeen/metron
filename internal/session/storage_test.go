package session

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mdabydeen/metron/llm"
)

func TestSessionStorageCannotIgnorePermissionHardeningFailure(t *testing.T) {
	s := store(t)
	dir := filepath.Join(s.Root, Dir)
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	called := false
	root, err := s.openStoreWithChmod(true, func(root *os.Root, name string, mode os.FileMode) error {
		called = true
		if name != Dir || mode != 0700 {
			t.Fatalf("incorrect hardening: %s %v", name, mode)
		}
		return os.ErrPermission
	})
	if !called || !errors.Is(err, os.ErrPermission) || root != nil {
		t.Fatalf("hardening bypassed: called=%v root=%v err=%v", called, root, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("storage initialized despite failure: %v %v", entries, err)
	}
}

func TestSessionListingClosedStoreReturnsFailure(t *testing.T) {
	s := store(t)
	if err := s.Save(meta("20260101-000001"), nil); err != nil {
		t.Fatal(err)
	}
	root, err := s.openStore(false)
	if err != nil {
		t.Fatal(err)
	}
	if err := root.Close(); err != nil {
		t.Fatal(err)
	}
	if ids, err := listSessionIDs(root); err == nil || ids != nil {
		t.Fatalf("closed store reported as valid list: %v %v", ids, err)
	}
}

func TestProjectValidationRejectsUnavailableOriginalLocation(t *testing.T) {
	parent := t.TempDir()
	path := filepath.Join(parent, "project")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	s := Store{Root: path}
	recorded, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.validateProject(recorded); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, filepath.Join(parent, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := s.validateProject(recorded); !os.IsNotExist(err) {
		t.Fatalf("unavailable project accepted: %v", err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	other, err := filepath.EvalSymlinks(filepath.Join(parent, "moved"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.validateProject(other); err == nil || !strings.Contains(err.Error(), "different project") {
		t.Fatalf("different project accepted: %v", err)
	}
}

func TestPruneRejectsInvalidStorageWithoutChangingIt(t *testing.T) {
	s := store(t)
	path := filepath.Join(s.Root, Dir)
	contents := "user file occupying storage path"
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	if removed, err := s.Prune(); err == nil || removed != 0 {
		t.Fatalf("invalid store reported pruned: removed=%d err=%v", removed, err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != contents {
		t.Fatalf("existing file changed: %q %v", got, err)
	}
}

type unavailableSessionInfo struct{ os.DirEntry }

func (unavailableSessionInfo) Info() (os.FileInfo, error) { return nil, os.ErrPermission }

func TestRetentionRequiresCompleteMetadataBeforeDeleting(t *testing.T) {
	s := store(t)
	id := "20260101-000001"
	if err := s.Save(meta(id), nil); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-s.ageLimit() - time.Hour)
	if err := os.Chtimes(s.Path(id), old, old); err != nil {
		t.Fatal(err)
	}
	root, err := s.openStore(false)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	entries, err := sessionEntries(root)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries=%v err=%v", entries, err)
	}
	before, err := os.ReadFile(s.Path(id))
	if err != nil {
		t.Fatal(err)
	}
	// Even after one expired candidate was inspected, a later metadata error
	// must stop before deleting any candidate.
	entries = append(entries, unavailableSessionInfo{entries[0]})
	if count, err := s.pruneEntries(root, entries); count != 0 || !errors.Is(err, os.ErrPermission) {
		t.Fatalf("partial prune: count=%d err=%v", count, err)
	}
	if err := root.Close(); err != nil {
		t.Fatal(err)
	}
	if count, err := s.pruneStore(root); count != 0 || err == nil {
		t.Fatalf("closed store accepted: count=%d err=%v", count, err)
	}
	if got, err := os.ReadFile(s.Path(id)); err != nil || string(got) != string(before) {
		t.Fatalf("session changed: %q %v", got, err)
	}
}

func TestSessionStorageRejectsSymlinks(t *testing.T) {
	for _, target := range []string{".metron", ".metron/sessions", ".metron/.gitignore"} {
		t.Run(target, func(t *testing.T) {
			s := store(t)
			outside := t.TempDir()
			path := filepath.Join(s.Root, target)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, path); err != nil {
				t.Fatal(err)
			}
			if err := s.Save(meta("20260101-000001"), nil); err == nil {
				t.Fatal("symlink accepted")
			}
			entries, err := os.ReadDir(outside)
			if err != nil || len(entries) != 0 {
				t.Fatalf("outside modified: %v %v", entries, err)
			}
		})
	}
	s := store(t)
	if err := s.ensureDir(); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "private")
	if err := os.WriteFile(outside, []byte("SECRET"), 0600); err != nil {
		t.Fatal(err)
	}
	id := "20260101-000001"
	if err := os.Symlink(outside, s.Path(id)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Load(id); err == nil {
		t.Fatal("loaded symlink")
	}
	if err := s.Save(meta(id), nil); err == nil {
		t.Fatal("saved to symlink")
	}
	if err := s.Delete(id); err == nil {
		t.Fatal("deleted symlink")
	}
	ids, err := s.List()
	if err != nil || len(ids) != 0 {
		t.Fatal(ids, err)
	}
	b, err := os.ReadFile(outside)
	if err != nil || string(b) != "SECRET" {
		t.Fatal(string(b), err)
	}
}

func TestSessionLimitsPreservePreviousCopy(t *testing.T) {
	s := store(t)
	s.MaxBytes = 1024
	id := "20260101-000001"
	if err := s.Save(meta(id), []llm.Message{{Role: "user", Content: "keep me"}}); err != nil {
		t.Fatal(err)
	}
	for _, messages := range [][]llm.Message{
		{{Role: "user", Content: strings.Repeat("x", 2000)}},
		{{Role: "user", Content: strings.Repeat("\x00", 500)}},
		make([]llm.Message, maxMessages+1),
	} {
		if err := s.Save(meta(id), messages); err == nil {
			t.Fatal("oversized session accepted")
		}
	}
	_, messages, err := s.Load(id)
	if err != nil || messages[0].Content != "keep me" {
		t.Fatal(messages, err)
	}
	s.MaxBytes = 100
	if _, _, err := s.Load(id); err == nil {
		t.Fatal("load size limit ignored")
	}
}

func TestSessionsOmitRawCodeAndValidateRepository(t *testing.T) {
	s := store(t)
	id := "20260101-000001"
	var call llm.ToolCall
	call.Function.Name = "edit_file"
	call.Function.Arguments = map[string]any{"search": "SECRET"}
	messages := []llm.Message{{Role: "tool", ToolName: "view_slice", Content: "SECRET"}, {Role: "assistant", ToolCalls: []llm.ToolCall{call}}}
	if err := s.Save(meta(id), messages); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(s.Path(id))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "SECRET") {
		t.Fatal("raw tool source persisted")
	}
	// Saving must not mutate the agent's live call arguments.
	if messages[1].ToolCalls[0].Function.Arguments["search"] != "SECRET" {
		t.Fatal("save mutated live state")
	}
	other := store(t)
	if err := other.ensureDir(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other.Path(id), data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := other.Load(id); err == nil || !strings.Contains(err.Error(), "different project") {
		t.Fatal(err)
	}
	for _, version := range []string{"-1", "99"} {
		forged := strings.Replace(string(data), `"version":1`, `"version":`+version, 1)
		if err := os.WriteFile(s.Path(id), []byte(forged), 0600); err != nil {
			t.Fatal(err)
		}
		if _, _, err := s.Load(id); err == nil {
			t.Fatal("unknown version accepted")
		}
	}
}

func TestSessionRetentionAndDeletion(t *testing.T) {
	s := store(t)
	s.MaxSessions = 2
	for _, id := range []string{"20260101-000001", "20260101-000002", "20260101-000003"} {
		if err := s.Save(meta(id), nil); err != nil {
			t.Fatal(err)
		}
	}
	ids, err := s.List()
	if err != nil || len(ids) != 2 {
		t.Fatal(ids, err)
	}
	stale := time.Now().Add(-31 * 24 * time.Hour)
	if err := os.Chtimes(s.Path(ids[0]), stale, stale); err != nil {
		t.Fatal(err)
	}
	count, err := s.Prune()
	if err != nil || count != 1 {
		t.Fatal(count, err)
	}
	ids, err = s.List()
	if err != nil || len(ids) != 1 {
		t.Fatal(ids, err)
	}
	if err := s.Delete(ids[0]); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("../outside"); err == nil {
		t.Fatal("invalid delete id")
	}
	if err := s.Delete(ids[0]); err == nil {
		t.Fatal("missing delete did not report error")
	}
	if count, err := (Store{Root: t.TempDir()}).Prune(); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}

func TestSessionIDsDoNotCollideWithinTheSameTimestamp(t *testing.T) {
	now := time.Now()
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		id := NewID(now)
		if !ValidID(id) || seen[id] {
			t.Fatal("invalid or repeated session id", id)
		}
		seen[id] = true
	}
}

type failedSessionFile struct {
	*os.File
	writeErr, closeErr error
	short              bool
	closed             bool
}

func (f *failedSessionFile) Write(b []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	if f.short {
		return f.File.Write(b[:len(b)/2])
	}
	return f.File.Write(b)
}
func (f *failedSessionFile) Close() error {
	f.closed = true
	err := f.File.Close()
	if f.closeErr != nil {
		return f.closeErr
	}
	return err
}

func TestSessionCommitPreservesPreviousCopyOnStorageFailure(t *testing.T) {
	writeFailure := errors.New("disk full")
	closeFailure := errors.New("close failed")
	for _, tc := range []struct {
		name                     string
		writeErr, closeErr, want error
		short                    bool
	}{
		{name: "write", writeErr: writeFailure, want: writeFailure},
		{name: "close", closeErr: closeFailure, want: closeFailure},
		{name: "write and close", writeErr: writeFailure, closeErr: closeFailure, want: writeFailure},
		{name: "short write", short: true, want: io.ErrShortWrite},
		{name: "successful replacement"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := t.TempDir()
			root, err := os.OpenRoot(path)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			if err := root.WriteFile("saved.jsonl", []byte("previous transcript"), 0600); err != nil {
				t.Fatal(err)
			}
			file, err := root.OpenFile("pending.tmp", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				t.Fatal(err)
			}
			wrapped := &failedSessionFile{File: file, writeErr: tc.writeErr, closeErr: tc.closeErr, short: tc.short}
			err = commitSessionFile(root, "pending.tmp", "saved.jsonl", wrapped, []byte("next transcript"))
			if !errors.Is(err, tc.want) || !wrapped.closed {
				t.Fatalf("err=%v closed=%v", err, wrapped.closed)
			}
			want := "previous transcript"
			if tc.want == nil {
				want = "next transcript"
			}
			data, err := root.ReadFile("saved.jsonl")
			if err != nil || string(data) != want {
				t.Fatalf("saved=%q err=%v", data, err)
			}
			entries, err := os.ReadDir(path)
			if err != nil || len(entries) != 1 || entries[0].Name() != "saved.jsonl" {
				t.Fatal("temporary data leaked", entries, err)
			}
		})
	}
}

func TestSessionCommitRenameFailureCleansTemporaryFile(t *testing.T) {
	path := t.TempDir()
	root, err := os.OpenRoot(path)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := root.Mkdir("target", 0700); err != nil {
		t.Fatal(err)
	}
	file, err := root.OpenFile("pending.tmp", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err := commitSessionFile(root, "pending.tmp", "target", file, []byte("private transcript")); err == nil {
		t.Fatal("rename failure ignored")
	}
	if _, err := root.Lstat("pending.tmp"); !os.IsNotExist(err) {
		t.Fatal("temporary file retained", err)
	}
	info, err := root.Lstat("target")
	if err != nil || !info.IsDir() {
		t.Fatal("target changed", info, err)
	}
}

func TestSessionOperationsReportUnavailableStore(t *testing.T) {
	s := Store{Root: filepath.Join(t.TempDir(), "missing")}
	if err := s.Save(meta("20260101-000001"), nil); err == nil {
		t.Fatal("saved under missing project")
	}
	if err := s.ensureDir(); err == nil {
		t.Fatal("created store under missing project")
	}
	if err := s.Delete("20260101-000001"); err == nil {
		t.Fatal("deleted from missing project")
	}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := root.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := sessionEntries(root); err == nil {
		t.Fatal("closed store reported empty")
	}
}

func TestSessionRetentionPreservesFilesOnPermissionFailure(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("requires Unix permission enforcement")
	}
	s := store(t)
	id := "20260101-000001"
	if err := s.Save(meta(id), []llm.Message{{Role: "user", Content: "keep me"}}); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-31 * 24 * time.Hour)
	if err := os.Chtimes(s.Path(id), old, old); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(s.Path(id))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(s.dir(), 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(s.dir(), 0700) })
	if n, err := s.Prune(); err == nil || n != 0 {
		t.Fatal("failed prune reported success", n, err)
	}
	if err := s.Delete(id); err == nil {
		t.Fatal("failed deletion reported success")
	}
	got, err := os.ReadFile(s.Path(id))
	if err != nil || string(got) != string(original) {
		t.Fatal("previous transcript changed", err)
	}
	if err := os.Chmod(s.dir(), 0100); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Prune(); err == nil || n != 0 {
		t.Fatal("unreadable store reported fully pruned", n, err)
	}
	if err := os.Chmod(s.dir(), 0000); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Prune(); err == nil || n != 0 {
		t.Fatal("inaccessible store reported fully pruned", n, err)
	}
}

func TestSessionRetentionTiesKeepNewestID(t *testing.T) {
	s := store(t)
	ids := []string{"20260101-000001", "20260101-000002", "20260101-000003"}
	for _, id := range ids {
		if err := s.Save(meta(id), nil); err != nil {
			t.Fatal(err)
		}
	}
	sameTime := time.Now().Add(-time.Hour)
	for _, id := range ids {
		if err := os.Chtimes(s.Path(id), sameTime, sameTime); err != nil {
			t.Fatal(err)
		}
	}
	s.MaxSessions = 1
	if n, err := s.Prune(); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	kept, err := s.List()
	if err != nil || len(kept) != 1 || kept[0] != ids[2] {
		t.Fatal("non-deterministic tied retention", kept, err)
	}
}

func TestSessionReadAndIgnoreMarkerPermissionFailures(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("requires Unix permission enforcement")
	}
	s := store(t)
	id := "20260101-000001"
	if err := s.Save(meta(id), nil); err != nil {
		t.Fatal(err)
	}
	file := s.Path(id)
	if err := os.Chmod(file, 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(file, 0600) })
	if _, _, err := s.Load(id); err == nil || !strings.Contains(err.Error(), "open session") {
		t.Fatal("unreadable transcript ignored", err)
	}
	if err := os.Chmod(s.dir(), 0100); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(s.dir(), 0700) })
	if _, err := s.List(); err == nil {
		t.Fatal("unreadable directory reported as empty")
	}
	if err := os.Chmod(s.dir(), 0700); err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(s.Root, Dir)
	marker := filepath.Join(parent, ".gitignore")
	if err := os.WriteFile(marker, []byte("old marker"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(parent, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(parent, 0700) })
	if err := s.ensureDir(); err == nil {
		t.Fatal("ignore marker failure ignored")
	}
	got, err := os.ReadFile(marker)
	if err != nil || string(got) != "old marker" {
		t.Fatal("failed marker write changed contents", string(got), err)
	}
	entries, err := os.ReadDir(s.Root)
	if err != nil || len(entries) != 1 || entries[0].Name() != Dir {
		t.Fatal("failed marker write leaked temporary data", entries, err)
	}
}
