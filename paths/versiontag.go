package paths

import "regexp"

// DevelTag is what `--version` prints before the digest for a build that set no release tag.
const DevelTag = "devel"

// releaseTagForm is a release tag as the release workflow's trigger names it.
var releaseTagForm = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// IsReleaseTag reports whether v is a release tag: v<major>.<minor>.<patch>.
func IsReleaseTag(v string) bool { return releaseTagForm.MatchString(v) }

// IsVersionTag reports whether v is what `--version` prints before the digest: a release tag, or
// DevelTag. A caller that reads `--version` accepts nothing else there.
func IsVersionTag(v string) bool { return v == DevelTag || IsReleaseTag(v) }
