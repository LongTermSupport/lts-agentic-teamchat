package rules

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Scan runs the gitleaks release over the files under dir, with no git history and the given
// configuration, and returns each finding by its path relative to dir. The report is redacted, so a
// value never reaches the output or the report; a finding is a rule and a position. A run that did
// not finish, or a report that cannot be read, is an error and not an empty result.
func (g execGitleaks) Scan(dir string, config []byte) (found []finding, err error) {
	if !g.verified {
		return nil, fmt.Errorf("%s: its version was not checked against the locked one, so it does not scan", g.path)
	}
	work, err := os.MkdirTemp("", "gitleaks-run-")
	if err != nil {
		return nil, fmt.Errorf("%s: no directory for its configuration and report: %w", g.path, err)
	}
	defer func() {
		if rmErr := os.RemoveAll(work); rmErr != nil && err == nil {
			found, err = nil, fmt.Errorf("%s: its configuration and report were not removed: %w", g.path, rmErr)
		}
	}()
	configPath, reportPath := filepath.Join(work, "gitleaks.toml"), filepath.Join(work, "report.json")
	if err := os.WriteFile(configPath, config, 0o600); err != nil {
		return nil, fmt.Errorf("%s: its configuration was not written: %w", g.path, err)
	}
	cmd, err := g.command("dir", dir, "--config", configPath, "--report-format", "json", "--report-path", reportPath, "--redact", "--no-banner", "--exit-code", "0", "--ignore-gitleaks-allow")
	if err != nil {
		return nil, fmt.Errorf("%s dir could not run: %w", g.path, err)
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("%s dir exited with an error: %w: %s", g.path, err, strings.TrimSpace(string(out)))
	}
	data, err := os.ReadFile(filepath.Clean(reportPath))
	if err != nil {
		return nil, fmt.Errorf("%s dir wrote no report: %w", g.path, err)
	}
	var report []struct {
		RuleID    string
		File      string
		StartLine int
	}
	if err := json.Unmarshal(data, &report); err != nil {
		return nil, fmt.Errorf("%s dir wrote a report that is not a list of findings: %w", g.path, err)
	}
	for _, r := range report {
		rel, err := filepath.Rel(dir, r.File)
		if err != nil {
			return nil, fmt.Errorf("%s dir reported %s, which is not under %s: %w", g.path, r.File, dir, err)
		}
		found = append(found, finding{File: filepath.ToSlash(rel), Line: r.StartLine, Rule: r.RuleID})
	}
	return found, nil
}
