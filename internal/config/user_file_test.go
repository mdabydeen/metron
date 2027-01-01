package config

import (
	"path/filepath"
	"testing"
)

func TestUserFile(t *testing.T) {
	t.Setenv("METRON_CONFIG", "/x/mine.json")
	t.Setenv("METRON_CONFIG_DIR", "/base")
	t.Setenv("HOME", "")
	if got, err := UserFile(); got != "/x/mine.json" || err != nil {
		t.Errorf("UserFile() = %q, %v, want METRON_CONFIG", got, err)
	}
	t.Setenv("METRON_CONFIG", "")
	if got, err := UserFile(); got != filepath.Join("/base", ".metron", "config.json") || err != nil {
		t.Errorf("UserFile() = %q, %v, want METRON_CONFIG_DIR", got, err)
	}
	t.Setenv("METRON_CONFIG_DIR", "")
	if got, err := UserFile(); err == nil {
		t.Errorf("UserFile() = %q without a home directory", got)
	}
}
