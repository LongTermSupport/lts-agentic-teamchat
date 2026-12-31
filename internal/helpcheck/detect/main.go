// Command detect is the gate's help-detector stage, run from the repository root. The judgement
// is internal/helpcheck.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/helpcheck"
)

func main() {
	os.Exit(run(context.Background(), ".", os.Stderr))
}

// run judges the commands of the tree at root and returns the exit code.
func run(ctx context.Context, root string, stderr io.Writer) int {
	found, err := detect(ctx, root)
	said := strings.Join(found, "\n")
	if err != nil {
		said = "help detector: " + err.Error()
	}
	if said == "" {
		return 0
	}
	if _, err := fmt.Fprintln(stderr, said); err != nil {
		return 2
	}
	return 1
}

func detect(ctx context.Context, root string) (found []string, err error) {
	dir, err := os.MkdirTemp("", "helpcheck-")
	if err != nil {
		return nil, fmt.Errorf("make a build directory: %w", err)
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	return helpcheck.Detect(ctx, os.DirFS(filepath.Join(root, "cmd")), helpcheck.Commands(),
		helpcheck.Build(root, dir), helpcheck.Exec(dir))
}
