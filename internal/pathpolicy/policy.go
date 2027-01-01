// Package pathpolicy defines the same exclusion rules for every source reader.
package pathpolicy

import (
	"fmt"
	"path"
	"strings"
)

// Defaults excludes common credential files. An explicitly trusted user config
// may replace these defaults; .git, .metron and .tags are always internal state.
func Defaults() []string {
	return []string{".env", ".env.*", "*.pem", "*.key", "credentials.json", ".ssh/**", ".aws/**"}
}

// Policy is a set of excluded globs. Nil patterns mean Defaults; an empty,
// non-nil slice excludes nothing beyond metron's own state and .git.
type Policy struct{ Patterns []string }

// Rules returns the patterns in force.
func (p Policy) Rules() []string {
	if p.Patterns == nil {
		return Defaults()
	}
	return p.Patterns
}

// Validate rejects patterns Denied cannot apply as written.
func Validate(patterns []string) error {
	if len(patterns) > 128 {
		return fmt.Errorf("excluded_paths permits at most 128 patterns")
	}
	for _, pattern := range patterns {
		if pattern == "" || len(pattern) > 512 || strings.HasPrefix(pattern, "!") || strings.ContainsAny(pattern, "\\\n\r\x00") || strings.HasPrefix(pattern, "/") {
			return fmt.Errorf("invalid exclusion %q: use a relative slash-separated glob without negation", pattern)
		}
		for _, seg := range strings.Split(pattern, "/") {
			if seg == ".." {
				return fmt.Errorf("invalid exclusion %q: parent traversal is not allowed", pattern)
			}
			if _, err := path.Match(seg, ""); err != nil {
				return fmt.Errorf("invalid exclusion %q: %w", pattern, err)
			}
		}
	}
	return nil
}

// Denied accepts a slash-separated project-relative path. Rules without a slash
// match any path component; ** matches zero or more directories. A directory
// exclusion also excludes its descendants.
func (p Policy) Denied(relative string) bool {
	relative = strings.TrimPrefix(path.Clean(relative), "./")
	parts := strings.Split(strings.ToLower(relative), "/")
	for _, part := range parts {
		if strings.EqualFold(part, ".git") || strings.EqualFold(part, ".metron") || strings.EqualFold(part, ".tags") {
			return true
		}
	}
	for _, rule := range p.Rules() {
		rule = strings.ToLower(strings.TrimSuffix(rule, "/"))
		if !strings.Contains(rule, "/") {
			for _, part := range parts {
				if ok, _ := path.Match(rule, part); ok {
					return true
				}
			}
			continue
		}
		pattern := strings.Split(rule, "/")
		for end := 1; end <= len(parts); end++ {
			if match(pattern, parts[:end]) {
				return true
			}
		}
	}
	return false
}

func match(pattern, parts []string) bool {
	if len(pattern) == 0 {
		return len(parts) == 0
	}
	if pattern[0] == "**" {
		for i := 0; i <= len(parts); i++ {
			if match(pattern[1:], parts[i:]) {
				return true
			}
		}
		return false
	}
	if len(parts) == 0 {
		return false
	}
	ok, _ := path.Match(pattern[0], parts[0])
	return ok && match(pattern[1:], parts[1:])
}

// RGArgs applies exclusions before source content is read by ripgrep.
func (p Policy) RGArgs() []string {
	rules := append([]string{".git", ".metron", ".tags"}, p.Rules()...)
	args := make([]string, 0, len(rules))
	for _, rule := range rules {
		args = append(args, "--iglob=!"+strings.TrimSuffix(rule, "/"))
	}
	return args
}
