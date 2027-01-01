package session

import (
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// FormatVersion is written to every transcript. Any other version is refused.
const FormatVersion = 1

// Limits used when a Store leaves its own unset, and the most messages a
// transcript may hold.
const (
	defaultMaxBytes    = 4 << 20
	defaultMaxSessions = 50
	maxMessages        = 1000
)

func (s Store) byteLimit() int {
	if s.MaxBytes > 0 {
		return s.MaxBytes
	}
	return defaultMaxBytes
}
func (s Store) countLimit() int {
	if s.MaxSessions > 0 {
		return s.MaxSessions
	}
	return defaultMaxSessions
}
func (s Store) ageLimit() time.Duration {
	if s.MaxAge > 0 {
		return s.MaxAge
	}
	return 30 * 24 * time.Hour
}

// openStore uses directory handles for confinement, and rejects symlinks to
// other in-project directories as well as escapes out of the project.
func (s Store) openStore(create bool) (*os.Root, error) {
	return s.openStoreWithChmod(create, func(root *os.Root, name string, mode os.FileMode) error { return root.Chmod(name, mode) })
}

func (s Store) openStoreWithChmod(create bool, chmod func(*os.Root, string, os.FileMode) error) (*os.Root, error) {
	root, err := os.OpenRoot(s.Root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	for _, name := range []string{Dir, filepath.Join(Dir, "sessions")} {
		if create {
			if err := root.Mkdir(name, 0700); err != nil && !os.IsExist(err) {
				return nil, err
			}
		}
		info, err := root.Lstat(name)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("session directory %s must be a real directory", name)
		}
		if create && info.Mode().Perm()&0077 != 0 {
			if err := chmod(root, name, 0700); err != nil {
				return nil, err
			}
		}
	}
	if create {
		marker := filepath.Join(Dir, ".gitignore")
		if info, err := root.Lstat(marker); err == nil && !info.Mode().IsRegular() {
			return nil, fmt.Errorf("session ignore marker must be a regular file")
		}
		existing, err := root.ReadFile(marker)
		if err != nil || strings.TrimSpace(string(existing)) != "*" {
			if err := atomicSave(root, marker, []byte("*\n")); err != nil {
				return nil, err
			}
		}
	}
	return root.OpenRoot(filepath.Join(Dir, "sessions"))
}

func regularFile(root *os.Root, name string) error {
	info, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("session %s must be a regular file", name)
	}
	return nil
}

func atomicSave(root *os.Root, name string, data []byte) error {
	if info, err := root.Lstat(name); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("session target must be a regular file")
	}
	tmp := ".save-" + rand.Text() + ".tmp"
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	return commitSessionFile(root, tmp, name, f, data)
}

// commitSessionFile publishes only a fully written, successfully closed file.
// Keeping the commit boundary on an io.WriteCloser lets storage failures be
// exercised without exhausting the filesystem or changing process-wide state.
func commitSessionFile(root *os.Root, tmp, name string, f io.WriteCloser, data []byte) error {
	defer func() { _ = root.Remove(tmp) }()
	n, err := f.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	if err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return root.Rename(tmp, name)
}

// Delete removes one saved session.
func (s Store) Delete(id string) error {
	if !ValidID(id) {
		return fmt.Errorf("%q is not a session id", id)
	}
	root, err := s.openStore(false)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	name := id + ".jsonl"
	if err := regularFile(root, name); err != nil {
		return err
	}
	return root.Remove(name)
}

// Prune removes oldest saved files by last-write time, not session start time,
// so a resumed conversation is retained. It never follows symlinks.
func (s Store) Prune() (int, error) {
	root, err := s.openStore(false)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer func() { _ = root.Close() }()
	return s.pruneStore(root)
}

func (s Store) pruneStore(root *os.Root) (int, error) {
	entries, err := sessionEntries(root)
	if err != nil {
		return 0, err
	}
	return s.pruneEntries(root, entries)
}

func (s Store) pruneEntries(root *os.Root, entries []os.DirEntry) (int, error) {
	type candidate struct {
		name     string
		modified time.Time
	}
	var files []candidate
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			return 0, err
		}
		files = append(files, candidate{entry.Name(), info.ModTime()})
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].modified.Equal(files[j].modified) {
			return files[i].name > files[j].name
		}
		return files[i].modified.After(files[j].modified)
	})
	cutoff := time.Now().Add(-s.ageLimit())
	removed := 0
	for i, file := range files {
		if i < s.countLimit() && !file.modified.Before(cutoff) {
			continue
		}
		if err := root.Remove(file.name); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

func sessionEntries(root *os.Root) ([]os.DirEntry, error) {
	directory, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	return readSessionEntries(directory)
}

type directoryReader interface {
	ReadDir(int) ([]os.DirEntry, error)
}

func readSessionEntries(directory directoryReader) ([]os.DirEntry, error) {
	var entries []os.DirEntry
	seen := 0
	for {
		batch, err := directory.ReadDir(100)
		for _, entry := range batch {
			seen++
			if seen > 10000 {
				return nil, fmt.Errorf("session directory exceeds 10000 entries")
			}
			id := strings.TrimSuffix(entry.Name(), ".jsonl")
			if entry.Type().IsRegular() && strings.HasSuffix(entry.Name(), ".jsonl") && ValidID(id) {
				entries = append(entries, entry)
			}
		}
		if err == io.EOF {
			return entries, nil
		}
		if err != nil {
			return nil, err
		}
	}
}
