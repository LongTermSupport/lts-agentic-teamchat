package subagent

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// OwnBinary is the Own for the running binary at exe: a command word is it when resolve, which
// follows a bare name through the path and any symlink to the file it names, lands on the same
// file as exe does. A word resolve cannot place is not the binary, and neither is anything when
// exe itself cannot be placed.
func OwnBinary(exe string, resolve func(word string) (string, bool)) Own {
	self, ok := resolve(exe)
	if !ok {
		return nil
	}
	return func(word string) bool {
		got, ok := resolve(word)
		return ok && got == self
	}
}

// SelfOwn is the Own for the binary that is running: a command word is it when the word, looked
// up on the path when it has no directory and followed through every symlink, is the same file
// as the running binary. Nil when the running binary cannot be placed, which finds no renames.
func SelfOwn() Own {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	self, err := os.Stat(exe)
	if err != nil {
		return nil
	}
	return func(word string) bool {
		path, ok := resolveOnDisk(word)
		if !ok {
			return false
		}
		got, serr := os.Stat(path)
		return serr == nil && os.SameFile(self, got)
	}
}

// resolveOnDisk is the file a command word names: found on the path when it holds no slash, then
// with its symlinks followed. A word that names no file is not placed.
func resolveOnDisk(word string) (string, bool) {
	if !strings.Contains(word, "/") {
		found, err := exec.LookPath(word)
		if err != nil {
			return "", false
		}
		word = found
	}
	target, err := filepath.EvalSymlinks(word)
	if err != nil {
		return "", false
	}
	return target, true
}
