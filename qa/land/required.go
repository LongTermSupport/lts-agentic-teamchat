package land

import (
	"fmt"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v3"
)

type requiredFile struct {
	RequiredChecks []struct {
		Context string `yaml:"context"`
	} `yaml:"requiredChecks"`
}

// ReadRequired returns the contexts listed under requiredChecks in the actions-qa-ci
// configuration at path, in file order. A file that lists none is a failure.
func ReadRequired(path string) ([]string, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("land: read required checks: %w", err)
	}
	var f requiredFile
	if err := yaml.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("land: parse %s: %w", path, err)
	}
	if len(f.RequiredChecks) == 0 {
		return nil, fmt.Errorf("land: %s has no requiredChecks", path)
	}
	contexts := make([]string, 0, len(f.RequiredChecks))
	for i, c := range f.RequiredChecks {
		if c.Context == "" {
			return nil, fmt.Errorf("land: %s: required check %d without a context", path, i+1)
		}
		contexts = append(contexts, c.Context)
	}
	return contexts, nil
}
