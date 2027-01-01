package session

import (
	"bytes"
	"encoding/json"
	"os"
)

// inputFile holds one JSON string per request typed, next to the saved sessions.
const inputFile = "input.ndjson"

// maxInputs is how many requests are offered again.
const maxInputs = 500

// RecordInput adds a request to the input history.
func (s Store) RecordInput(text string) error { return s.appendLine(inputFile, text) }

// Inputs returns the latest requests, oldest first.
func (s Store) Inputs() ([]string, error) {
	data, err := s.readLines(inputFile)
	if err != nil {
		return nil, err
	}
	var inputs []string
	for line := range bytes.Lines(data) {
		var text string
		if json.Unmarshal(line, &text) == nil {
			inputs = append(inputs, text)
		}
	}
	return inputs[max(len(inputs)-maxInputs, 0):], nil
}

// ClearInputs deletes the input history.
func (s Store) ClearInputs() error { return s.removeLines(inputFile) }

// readLines returns what the named file holds, or nothing if there is none.
func (s Store) readLines(name string) ([]byte, error) {
	root, err := s.openStore(false)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return readLog(root, name)
}
