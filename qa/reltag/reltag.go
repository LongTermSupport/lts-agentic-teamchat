// Package reltag checks the tag a release is cut from: an annotated tag, signed by a key the
// repository lists, that names the version and the commit being released.
package reltag

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// ListPath is the allowed-signers file of the keys trusted to sign a release tag.
const ListPath = ".github/release-tag-signers"

const signatureHead = "\n-----BEGIN SSH SIGNATURE-----\n"

var goodRE = regexp.MustCompile(`(?m)^Good "git" signature for (\S+) with `)

// Release is what is being released: the tag and the commit, in the repository at Dir. ListRef
// is the ref the list of signers is read from, whatever the tag points at.
type Release struct {
	Dir, Tag, Commit, ListRef string
}

// Check is the listed name of the signer of the release's tag, or why the tag is refused.
func Check(ctx context.Context, r Release) (string, error) {
	ref := "refs/tags/" + r.Tag
	kind, err := git(ctx, r.Dir, "cat-file", "-t", ref)
	if err != nil {
		return "", fmt.Errorf("there is no tag %s: %w", r.Tag, err)
	}
	if strings.TrimSpace(kind) != "tag" {
		return "", fmt.Errorf("%s is not an annotated tag", r.Tag)
	}
	object, err := git(ctx, r.Dir, "cat-file", "tag", ref)
	if err != nil {
		return "", err
	}
	if !strings.Contains(object, signatureHead) {
		return "", fmt.Errorf("%s carries no SSH signature", r.Tag)
	}
	if err := names(object, r); err != nil {
		return "", err
	}
	return signer(ctx, r, ref)
}

// names holds the tag object's own headers to the release.
func names(object string, r Release) error {
	headers, _, _ := strings.Cut(object, "\n\n")
	said := map[string]string{}
	for _, line := range strings.Split(headers, "\n") {
		key, value, _ := strings.Cut(line, " ")
		said[key] = value
	}
	if said["tag"] != r.Tag {
		return fmt.Errorf("the tag object of %s names itself %q", r.Tag, said["tag"])
	}
	if said["type"] != "commit" || said["object"] != r.Commit {
		return fmt.Errorf("%s names %s %s, not the commit being released, %s", r.Tag, said["type"], said["object"], r.Commit)
	}
	return nil
}

// signer verifies the signature against the list as ListRef holds it.
func signer(ctx context.Context, r Release, ref string) (who string, err error) {
	list, err := git(ctx, r.Dir, "show", r.ListRef+":"+ListPath)
	if err != nil {
		return "", fmt.Errorf("the list of signers cannot be read from %s: %w", r.ListRef, err)
	}
	dir, err := os.MkdirTemp("", "reltag")
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	file := filepath.Join(dir, "allowed_signers")
	if err := os.WriteFile(file, []byte(list), 0o600); err != nil {
		return "", err
	}
	out, err := git(ctx, r.Dir, "-c", "gpg.format=ssh", "-c", "gpg.ssh.allowedSignersFile="+file, "verify-tag", ref)
	if err != nil {
		return "", fmt.Errorf("%s is not signed by a listed key: %w", r.Tag, err)
	}
	found := goodRE.FindStringSubmatch(out)
	if found == nil {
		return "", fmt.Errorf("%s is not signed by a listed key: git named no signer", r.Tag)
	}
	return found[1], nil
}

// git runs one git command in dir; its answer is standard output and standard error together,
// since a signature's verdict is printed to the latter.
func git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	var out, diag bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diag
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(diag.String()))
	}
	return out.String() + diag.String(), nil
}
