// Package good is a token-board package that reaches nothing it should not: harmless variables
// and names, near misses of the credential names, and no raw read.
package good

import (
	"os"
	"strings"
)

// Home reads a variable that is no credential's.
func Home() string { return os.Getenv("HOME_DIR") }

// homeName is a named constant: its value, not its being a name, is judged.
const homeName = "HOME_DIR"

// Named reads a variable that is no credential's through a named constant, and the git author's
// name, which holds AUTH only as part of a word.
func Named() (string, string) { return os.Getenv(homeName), os.Getenv("GIT_AUTHOR_NAME") }

// Names are near misses: a path segment that only starts with a credential store's name, a word.
const (
	Envelope = "envelope/.envelope"
	Policy   = "credentials-policy"
	Label    = "token-A"
	Example  = "dev.env.example"
)

// Join is no read.
func Join(a, b string) string { return strings.Join([]string{a, b}, "/") }
