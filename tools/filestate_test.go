package tools

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type failingFile struct {
	*os.File
	chmodErr, writeErr, closeErr error
	short, closed                bool
	writes                       int
}

func (f *failingFile) Chmod(mode os.FileMode) error {
	if f.chmodErr != nil {
		return f.chmodErr
	}
	return f.File.Chmod(mode)
}
func (f *failingFile) Write(data []byte) (int, error) {
	f.writes++
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	if f.short {
		return f.File.Write(data[:len(data)/2])
	}
	return f.File.Write(data)
}
func (f *failingFile) Close() error {
	f.closed = true
	err := f.File.Close()
	if f.closeErr != nil {
		return f.closeErr
	}
	return err
}

func TestWriteStateFailuresPreserveTargetAndCleanTemporaryData(t *testing.T) {
	failure := errors.New("storage failure")
	for _, stage := range []string{"create", "mode", "write", "short write", "close", "write and close", "success"} {
		t.Run(stage, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "target.txt")
			if err := os.WriteFile(path, []byte("current user contents"), 0644); err != nil {
				t.Fatal(err)
			}
			var file *failingFile
			create := func(dir, pattern string) (tempFile, error) {
				if stage == "create" {
					return nil, failure
				}
				raw, err := os.CreateTemp(dir, pattern)
				if err != nil {
					return nil, err
				}
				file = &failingFile{File: raw}
				switch stage {
				case "mode":
					file.chmodErr = failure
				case "write":
					file.writeErr = failure
				case "short write":
					file.short = true
				case "close":
					file.closeErr = failure
				case "write and close":
					file.writeErr = failure
					file.closeErr = errors.New("secondary close error")
				}
				return file, nil
			}
			err := writeStateWith(path, fileState{exists: true, data: []byte("new contents"), mode: 0600}, create)
			wantErr := failure
			if stage == "short write" {
				wantErr = io.ErrShortWrite
			}
			if stage == "success" {
				wantErr = nil
			}
			if !errors.Is(err, wantErr) {
				t.Fatal("wrong storage error", err, wantErr)
			}
			if file != nil && (!file.closed || stage == "mode" && file.writes != 0) {
				t.Fatal("file not closed or written after mode failure", file.closed, file.writes)
			}
			want := "current user contents"
			if stage == "success" {
				want = "new contents"
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != want {
				t.Fatal("unexpected target contents", string(data), err)
			}
			entries, err := os.ReadDir(root)
			if err != nil || len(entries) != 1 || entries[0].Name() != "target.txt" {
				t.Fatal("temporary data leaked", entries, err)
			}
		})
	}
}

type interruptedReader struct{}

func (interruptedReader) Read(p []byte) (int, error) {
	return copy(p, "partial contents"), io.ErrUnexpectedEOF
}

func TestReadContentsRejectsIncompleteAndGrowingContents(t *testing.T) {
	t.Run("interrupted", func(t *testing.T) {
		state, err := readContents(interruptedReader{}, "target.txt", 0600)
		if !errors.Is(err, io.ErrUnexpectedEOF) || state.exists || len(state.data) != 0 {
			t.Fatalf("partial state accepted: state=%+v err=%v", state, err)
		}
	})
	t.Run("grew after stat", func(t *testing.T) {
		reader := strings.NewReader(strings.Repeat("x", maxEditFileBytes+4096))
		state, err := readContents(reader, "target.txt", 0600)
		if err == nil || !strings.Contains(err.Error(), "grew past its size limit") || state.exists || len(state.data) != 0 {
			t.Fatalf("oversized state accepted: exists=%v bytes=%d err=%v", state.exists, len(state.data), err)
		}
		if reader.Len() != 4095 {
			t.Fatalf("read beyond size-detection byte: remaining=%d", reader.Len())
		}
	})
	t.Run("exact limit", func(t *testing.T) {
		contents := strings.Repeat("x", maxEditFileBytes)
		state, err := readContents(strings.NewReader(contents), "target.txt", 0640)
		if err != nil || !state.exists || state.mode != 0640 || string(state.data) != contents {
			t.Fatalf("valid state rejected: exists=%v mode=%v bytes=%d err=%v", state.exists, state.mode, len(state.data), err)
		}
	})
}

func TestReadStateInaccessibleParentIsNotAnAbsentFile(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("requires Unix permission enforcement")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "target.txt")
	if err := os.WriteFile(path, []byte("user contents"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0700) })
	state, err := readState(path)
	if !errors.Is(err, os.ErrPermission) || state.exists || len(state.data) != 0 {
		t.Fatalf("inaccessible file treated as absent: state=%+v err=%v", state, err)
	}
}

func TestEditDenialAndReplacedApprovalTargetPreserveFiles(t *testing.T) {
	for _, action := range []string{"deny", "in-project symlink", "outside symlink"} {
		t.Run(action, func(t *testing.T) {
			env := editEnv(t, "user.txt", "uncommitted user work\n")
			target := filepath.Join(env.Root, "other.txt")
			if action == "outside symlink" {
				target = filepath.Join(t.TempDir(), "other.txt")
			}
			writeFile(t, target, "user target\n")
			result := env.EditFile("user.txt", "uncommitted user work", "agent change", func(preview string) bool {
				if !strings.Contains(preview, "agent change") {
					t.Fatal("missing approval preview", preview)
				}
				if action == "deny" {
					return false
				}
				path := filepath.Join(env.Root, "user.txt")
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, path); err != nil {
					t.Fatal(err)
				}
				return true
			})
			want := "target path changed during approval"
			if action == "deny" {
				want = "Edit rejected by the operator"
			}
			if !strings.Contains(result, want) {
				t.Fatal(result)
			}
			data, err := os.ReadFile(target)
			if err != nil || string(data) != "user target\n" {
				t.Fatal("unapproved target changed", string(data), err)
			}
			if action == "deny" && read(t, env, "user.txt") != "uncommitted user work\n" {
				t.Fatal("denied edit applied")
			}
		})
	}
}

func TestEditStorageFailurePreservesOriginal(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("requires Unix directory permissions")
	}
	env := editEnv(t, "user.txt", "uncommitted user work\n")
	if err := os.Chmod(env.Root, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(env.Root, 0700) })
	result := env.EditFile("user.txt", "uncommitted user work", "agent change")
	if !strings.HasPrefix(result, "Edit failed:") || read(t, env, "user.txt") != "uncommitted user work\n" {
		t.Fatal("failed edit changed file ", result)
	}
}

func TestReadStateRefusesWhatItCannotRewrite(t *testing.T) {
	dir := t.TempDir()
	big := filepath.Join(dir, "big.txt")
	writeFile(t, big, "")
	if err := os.Truncate(big, maxEditFileBytes+1); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{dir: "not a regular file", big: "file exceeds"} {
		if _, err := readState(path); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("readState(%q) error = %v, want %q", path, err, want)
		}
	}
}
