package helpcheck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"time"
)

// runLimit bounds one run: help that takes this long is not help.
const runLimit = 30 * time.Second

// Exec runs binaries in dir with nothing of the caller's environment, so no setting or token of
// the caller reaches them. It is no sandbox: the user, the filesystem and the network are the
// caller's.
func Exec(dir string) Runner {
	return func(ctx context.Context, bin string, args ...string) (Result, error) {
		ctx, cancel := context.WithTimeout(ctx, runLimit)
		defer cancel()
		var stdout, stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Dir, cmd.Env = dir, []string{"HOME=" + dir}
		// A child of the binary that keeps its output open must not hold the run past its limit.
		cmd.WaitDelay = time.Second
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		var exited *exec.ExitError
		if err != nil && (!errors.As(err, &exited) || !exited.Exited()) {
			return Result{}, fmt.Errorf("run %s: %w", bin, err)
		}
		return Result{Code: cmd.ProcessState.ExitCode(), Stdout: stdout.String(), Stderr: stderr.String()}, nil
	}
}

// Build builds the commands of the tree at root into out.
func Build(root, out string) Builder {
	return func(ctx context.Context, name string) (string, error) {
		bin := filepath.Join(out, name)
		cmd := exec.CommandContext(ctx, "go", "build", "-buildvcs=false", "-o", bin, "./cmd/"+name)
		cmd.Dir = root
		if said, err := cmd.CombinedOutput(); err != nil {
			return "", fmt.Errorf("build cmd/%s: %w: %s", name, err, said)
		}
		return bin, nil
	}
}
