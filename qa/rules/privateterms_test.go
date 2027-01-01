package rules_test

import (
	"io/fs"
	"os"
	"strings"
	"testing"
)

// workflowText is one file of the repository's .github/workflows.
func workflowText(t *testing.T, name string) string {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("../../.github/workflows"), name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// jobText is the lines of one job of a workflow: from its key to the next job's key.
func jobText(t *testing.T, workflow, job string) string {
	t.Helper()
	_, rest, found := strings.Cut(workflow, "\n  "+job+":\n")
	if !found {
		t.Fatalf("the workflow has no job %q", job)
	}
	var lines []string
	for line := range strings.SplitSeq(rest, "\n") {
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") && strings.HasSuffix(line, ":") {
			break
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// The denylist scan passes with only a warning where it has no terms, on a pull request from a
// fork even when told to require them. The required rules check refuses such a run itself, and is
// told only whether the secret is set.
func TestTheRequiredRulesJobRefusesAMissingPrivateTermsSecret(t *testing.T) {
	ci := workflowText(t, "ci.yml")
	job := jobText(t, ci, "rules")
	_, steps, found := strings.Cut(job, "\n    steps:\n")
	if !found {
		t.Fatal("job rules has no steps")
	}
	var code []string
	for line := range strings.SplitSeq(steps, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			code = append(code, line)
		}
	}
	first, _, _ := strings.Cut(strings.TrimPrefix(strings.Join(code, "\n"), "      - "), "\n      - ")
	for _, want := range []string{
		"TERMS_SET: ${{ secrets.PRIVATE_TERMS != '' }}\n",
		`if [ "$TERMS_SET" != true ]; then`,
		"exit 1\n",
		"set -euo pipefail\n",
	} {
		if !strings.Contains(first+"\n", want) {
			t.Errorf("the first step of job rules lacks %q", want)
		}
	}
	for line := range strings.SplitSeq(job, "\n") {
		key := strings.TrimPrefix(strings.TrimSpace(line), "- ")
		if strings.HasPrefix(key, "continue-on-error:") || strings.HasPrefix(key, "if:") && line != "    if: ${{ always() }}" {
			t.Errorf("job rules can be skipped or passed over: %q", line)
		}
	}
	if n := strings.Count(ci, "secrets.PRIVATE_TERMS"); n != 1 {
		t.Errorf("ci.yml names the secret %d times, want once, as a yes or no", n)
	}
}

// The public-safety workflow is told to fail, not warn, where it has no terms.
func TestTheDenylistScanRequiresItsTerms(t *testing.T) {
	if !strings.Contains(workflowText(t, "public-safety.yml"), "\n      require-private-terms: true\n") {
		t.Error("public-safety.yml does not set require-private-terms: true")
	}
}
