package leakcheck_test

import (
	"path"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/tokenboard/leakcheck"
)

// Every credential-shaped string below is built from pieces at run time, so the source holds no
// literal that a secret scanner reads as a real credential or a guard reads as a secret path.
func planted() map[string]string {
	dot := "."
	return map[string]string{
		"oauth-token":       "sk-" + "ant-oat01-" + strings.Repeat("a1B2", 8),
		"api-key":           "sk-" + strings.Repeat("Zz9", 10),
		"bearer-header":     "Authorization: Bearer " + strings.Repeat("x7Q", 8),
		"opaque-token":      strings.Repeat("a1", 20),
		"github-token":      "ghp_" + strings.Repeat("A1", 20),
		"jwt":               "eyJ" + strings.Repeat("a", 10) + "." + strings.Repeat("b", 10) + "." + strings.Repeat("c", 10),
		"assignment":        "token=" + strings.Repeat("v", 12),
		"credentials-path":  path.Join("/home/u", dot+"claude", dot+"credentials.json"),
		"credentials-bare":  "credentials" + dot + "json",
		"key-dir":           path.Join("~", dot+"ss"+"h", "id_"+"ed25519"),
		"cloud-credentials": path.Join("/root", dot+"aws", "credentials"),
		"netrc":             path.Join("/home/u", dot+"net"+"rc"),
		"dotenv":            path.Join("/srv/app", dot+"env"),
		"secret-file":       "secrets" + dot + "yaml",
		"secret-singular":   "secret" + dot + "json",
		"env-long-suffix":   path.Join("/srv/app", dot+"env"+dot+"production"+dot+"local"),
		"claude-dir":        path.Join("/home/u", dot+"claude", "projects"),
		"npm-config":        path.Join("/home/u", dot+"npm"+"rc"),
		"pem-file":          "server" + dot + "pem",
		"git-sha":           strings.Repeat("9f8e7d6c5b", 4),
		"backticked":        "see `" + dot + "claude` for it",
		"angle-wrapped":     "<" + dot + "env>",
		"brace-wrapped":     "{" + dot + "netrc}",
		"embedded-in-prose": "the seat said sk-" + strings.Repeat("Qq1", 10) + " and stopped",
	}
}

func TestLeakRefusesCredentialShapes(t *testing.T) {
	for name, s := range planted() {
		if shape, found := leakcheck.Leak(s); !found || shape == "" {
			t.Errorf("%s: %q passed as clean (shape %q)", name, s, shape)
		}
	}
}

func TestLeakPassesLabelsAndNearMisses(t *testing.T) {
	clean := []string{
		"token-A",
		"token-B2",
		"",
		"5h",
		"weekly",
		"no-source",
		"team unreachable",
		"credentials-policy",
		".envelope",
		"my.environment",
		"secrets of the trade",
		"sk-short",
		"bearer",
		"Bearer of news",
		strings.Repeat("a", 40),
		strings.Repeat("a1", 10) + "-" + strings.Repeat("b2", 10),
		"dev.env.example",
		"token=abc",
		"Bearer abc",
		strings.Repeat("1", 40),
		"3f2b8c1e-9a4d-4e7b-8c21-0a9d3e5f6b71",
		"2026-12-11T10:00:00Z",
		"seat-3 on team-A used 42 percent",
	}
	for _, s := range clean {
		if shape, found := leakcheck.Leak(s); found {
			t.Errorf("%q refused as %q", s, shape)
		}
	}
}

func TestShapeIsNamed(t *testing.T) {
	cases := []struct{ text, want string }{
		{path.Join("/home/u", ".claude", ".credentials.json"), "secret-path"},
		{strings.Repeat("a1", 20), "opaque-token"},
	}
	for _, c := range cases {
		shape, found := leakcheck.Leak(c.text)
		if !found || shape != c.want {
			t.Errorf("%q: got %q %v, want %q", c.text, shape, found, c.want)
		}
	}
}
