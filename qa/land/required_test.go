package land

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "actions-qa-ci.yml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRequiredChecksAreReadInOrder(t *testing.T) {
	p := writeConfig(t, "other: 1\nrequiredChecks:\n  - context: go-qa / Scope\n    branch: default\n  - context: actions-qa-ci\n    branch: default\n")
	got, err := ReadRequired(p)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"go-qa / Scope", "actions-qa-ci"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestAFileWithoutRequiredChecksIsAFailure(t *testing.T) {
	_, err := ReadRequired(writeConfig(t, "other: 1\n"))
	refusal(t, err, "no requiredChecks")
}

func TestAnEmptyContextIsAFailure(t *testing.T) {
	_, err := ReadRequired(writeConfig(t, "requiredChecks:\n  - branch: default\n"))
	refusal(t, err, "without a context")
}

func TestAMissingFileIsAFailure(t *testing.T) {
	_, err := ReadRequired(filepath.Join(t.TempDir(), "absent.yml"))
	refusal(t, err, "absent.yml")
}

func TestUnparseableYamlIsAFailure(t *testing.T) {
	_, err := ReadRequired(writeConfig(t, "requiredChecks: [unclosed\n"))
	refusal(t, err, "actions-qa-ci.yml")
}
