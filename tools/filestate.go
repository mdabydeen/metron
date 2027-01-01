package tools

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// maxEditFileBytes bounds the files edit_file will load and rewrite.
const maxEditFileBytes = 8 << 20

// fileState is a file's contents and mode at one moment, so an edit can be tied
// to exactly what the operator was shown.
type fileState struct {
	data   []byte
	mode   os.FileMode
	exists bool
}

func readState(path string) (fileState, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return fileState{}, nil
	}
	if err != nil {
		return fileState{}, err
	}
	if !info.Mode().IsRegular() {
		return fileState{}, fmt.Errorf("not a regular file: %s", path)
	}
	if info.Size() > maxEditFileBytes {
		return fileState{}, fmt.Errorf("file exceeds %d bytes: %s", maxEditFileBytes, path)
	}
	f, err := os.Open(path)
	if err != nil {
		return fileState{}, err
	}
	defer f.Close()
	return readContents(f, path, info.Mode().Perm())
}

func readContents(reader io.Reader, path string, mode os.FileMode) (fileState, error) {
	data, err := io.ReadAll(io.LimitReader(reader, maxEditFileBytes+1))
	if err != nil {
		return fileState{}, err
	}
	if len(data) > maxEditFileBytes {
		return fileState{}, fmt.Errorf("file grew past its size limit: %s", path)
	}
	return fileState{data: data, mode: mode, exists: true}, nil
}

func sameState(a, b fileState) bool {
	return a.exists == b.exists && a.mode == b.mode && bytes.Equal(a.data, b.data)
}

// writeState writes via a temporary sibling so a failed write cannot truncate a user's file.
func writeState(path string, state fileState) error {
	return writeStateWith(path, state, func(dir, pattern string) (tempFile, error) {
		return os.CreateTemp(dir, pattern)
	})
}

type tempFile interface {
	io.WriteCloser
	Name() string
	Chmod(os.FileMode) error
}

func writeStateWith(path string, state fileState, create func(string, string) (tempFile, error)) error {
	f, err := create(filepath.Dir(path), ".metron-edit-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer func() { _ = os.Remove(name) }()
	if err = f.Chmod(state.mode); err == nil {
		var n int
		n, err = f.Write(state.data)
		if err == nil && n != len(state.data) {
			err = io.ErrShortWrite
		}
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(name, path)
}
