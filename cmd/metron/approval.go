package main

import (
	"bufio"
	"io"

	"github.com/mdabydeen/metron/internal/config"
)

// approver decides who approves each effect. Patches and commands are granted
// separately, so a grant for one never lets the other through. With -p nobody is
// there to ask, and only a flag grants anything: config alone is not enough.
func approver(cfg config.Config, f flags, out io.Writer, scanner *bufio.Scanner) func(kind, preview string) bool {
	interactive := f.prompt == ""
	granted := map[string]bool{
		"patch":   f.yes || interactive && cfg.AutoApprovePatches,
		"command": f.yesCommands || interactive && cfg.AutoApproveCommands,
	}
	return func(kind, preview string) bool {
		return granted[kind] || interactive && approve(out, scanner, kind, preview)
	}
}
