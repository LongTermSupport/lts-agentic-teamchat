// Package good is a token-board package that reaches nothing it should not: harmless variables
// and names, near misses of the credential names, and no raw read.
package good

import (
	"os"
	"strings"
)

// Home reads a variable that is no credential's.
func Home() string { return os.Getenv("HOME_DIR") }

// Names are near misses: a path segment that only starts with a credential store's name, a word.
const (
	Envelope = "envelope/.envelope"
	Policy   = "credentials-policy"
	Label    = "token-A"
)

// Join is no read.
func Join(a, b string) string { return strings.Join([]string{a, b}, "/") }
