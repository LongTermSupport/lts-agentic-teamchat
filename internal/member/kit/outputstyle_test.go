package kit

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/testfiles"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// maxOutputStyle bounds the style: it is sent with every request of a seat, so its size is a
// per-turn cost, and a style that grows past this is a decision for the owner, not a drift.
const maxOutputStyle = 2048

// styleText is the style split into its frontmatter and its body.
type styleText struct {
	front map[string]string
	body  string
}

func parseStyle(t *testing.T) styleText {
	t.Helper()
	text := string(outputStyle)
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		t.Fatalf("the output style does not start with a frontmatter fence:\n%s", text)
	}
	head, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		t.Fatalf("the output style's frontmatter is not closed:\n%s", text)
	}
	front := map[string]string{}
	for _, line := range strings.Split(head, "\n") {
		key, value, ok := strings.Cut(line, ": ")
		if !ok {
			t.Fatalf("frontmatter line %q is not a key: value", line)
		}
		if _, dup := front[key]; dup {
			t.Errorf("frontmatter key %q is given twice", key)
		}
		front[key] = value
	}
	return styleText{front: front, body: body}
}

// The kit writes the style at the plugin's output-styles/ directory, the bytes the binary embeds.
func TestAssembleWritesTheOutputStyle(t *testing.T) {
	into := emptyDir(t)
	kit := hostKit(t)
	if err := Assemble(into, kit, strings.NewReader("bin")); err != nil {
		t.Fatal(err)
	}
	if data := testfiles.Read(t, into, "plugin/teamchat/output-styles/seat.md"); !bytes.Equal(data, outputStyle) {
		t.Error("the output style is not the embedded one")
	}
	if got := strings.TrimPrefix(OutputStyle(kit), kit.PluginDir()+"/"); got != "output-styles/seat.md" {
		t.Errorf("output style path %s", got)
	}
}

// The name a launcher selects is the plugin's name and the style's own, and the file's name and
// its frontmatter name agree, so no reading of Claude Code's naming can select another style.
func TestTheOutputStyleNameIsTheFilesAndTheFrontmatters(t *testing.T) {
	file := strings.TrimSuffix(filepath.Base(OutputStyle(hostKit(t))), ".md")
	if want := paths.PluginName + ":" + file; paths.OutputStyleName != want {
		t.Errorf("paths.OutputStyleName is %q, the kit ships %q", paths.OutputStyleName, want)
	}
	if name := parseStyle(t).front["name"]; name != file {
		t.Errorf("frontmatter name %q, file name %q", name, file)
	}
}

// The style keeps Claude Code's coding instructions (a seat still does engineering), describes
// itself for the picker, and does not force itself on: the launcher selects it per seat, so a
// person's own session with the plugin enabled is untouched.
func TestTheOutputStyleFrontmatter(t *testing.T) {
	front := parseStyle(t).front
	if front["keep-coding-instructions"] != "true" {
		t.Errorf("keep-coding-instructions %q, want true", front["keep-coding-instructions"])
	}
	if strings.TrimSpace(front["description"]) == "" {
		t.Error("the style has no description")
	}
	if _, forced := front["force-for-plugin"]; forced {
		t.Error("the style forces itself for the plugin: selection is the launcher's, per seat")
	}
	for key := range front {
		switch key {
		case "name", "description", "keep-coding-instructions":
		default:
			t.Errorf("frontmatter key %q: a misspelt field is ignored without an error, so only known keys are allowed", key)
		}
	}
}

// The rules the style exists to give a seat, each pinned by the words that carry it (issue 167).
func TestTheOutputStyleStatesItsRules(t *testing.T) {
	body := parseStyle(t).body
	for _, rule := range []struct{ name, text string }{
		{"the terminal is not read", "Your terminal is not read"},
		{"one line after a send", "at most one line"},
		{"a stop rule's prefix is that line", "A stop rule that names a prefix is that line"},
		{"the message is never printed again", "Never print the message again"},
		{"no prose for a human", "no prose meant for a human"},
		{"a question for a human goes over teamchat", "never asked in the terminal"},
		{"findings go where git or the plan carries them", "where git or the plan carries them"},
		{"a failure is printed, never hidden", "A failure is printed"},
	} {
		if !strings.Contains(body, rule.text) {
			t.Errorf("the output style does not say %s (%q)", rule.name, rule.text)
		}
	}
}

// The style names no project, team, seat, host or path: the repository is public.
func TestTheOutputStyleIsBoundedAndNamesNoInstall(t *testing.T) {
	if len(outputStyle) > maxOutputStyle {
		t.Errorf("the output style is %d bytes, over %d", len(outputStyle), maxOutputStyle)
	}
	if !bytes.HasSuffix(outputStyle, []byte("\n")) || bytes.HasSuffix(outputStyle, []byte("\n\n")) {
		t.Error("the output style does not end in exactly one newline")
	}
	for _, word := range []string{"/home/", "/workspace", "podman", "fedora", "lightning", ".internal"} {
		if strings.Contains(string(outputStyle), word) {
			t.Errorf("the output style names %q", word)
		}
	}
}
