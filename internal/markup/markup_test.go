package markup_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/markup"
)

// fake is a resolver over fixed questions and issues, recording what it was asked.
type fake struct {
	questions map[int]string
	issues    map[string]string
	asked     []string
}

func (f *fake) Question(n int) (string, error) {
	f.asked = append(f.asked, "Q"+itoa(n))
	if u, ok := f.questions[n]; ok {
		return u, nil
	}
	return "", errors.New("no such question")
}

func (f *fake) Issue(repo string, n int) (string, error) {
	key := repo + "#" + itoa(n)
	f.asked = append(f.asked, key)
	if u, ok := f.issues[key]; ok {
		return u, nil
	}
	return "", errors.New("no such issue")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d []byte
	for ; n > 0; n /= 10 {
		d = append([]byte{byte('0' + n%10)}, d...)
	}
	return string(d)
}

func world() *fake {
	return &fake{
		questions: map[int]string{158: "https://matrix.to/#/!q:s/$newest?via=s", 7: "https://matrix.to/#/!q:s/$seven?via=s"},
		issues: map[string]string{
			"#159":                          "https://github.com/team/repo/issues/159",
			"owner/repo#12":                 "https://github.com/owner/repo/issues/12",
		},
	}
}

func TestExpandTurnsEachSettledTokenIntoALink(t *testing.T) {
	cases := []struct{ in, want string }{
		{"see [[Q158]] now", "see [Q158](<https://matrix.to/#/!q:s/$newest?via=s>) now"},
		{"the [[Q158|owner's ruling]]", "the [owner's ruling](<https://matrix.to/#/!q:s/$newest?via=s>)"},
		{"fix [[#159]]", "fix [#159](<https://github.com/team/repo/issues/159>)"},
		{"fix [[owner/repo#12]]", "fix [owner/repo#12](<https://github.com/owner/repo/issues/12>)"},
		{"[[#159|the bug]] and [[Q7]]", "[the bug](<https://github.com/team/repo/issues/159>) and [Q7](<https://matrix.to/#/!q:s/$seven?via=s>)"},
		{"no tokens here", "no tokens here"},
	}
	for _, c := range cases {
		got, err := markup.Expand(c.in, world())
		if err != nil {
			t.Fatalf("Expand(%q) refused: %v", c.in, err)
		}
		if got != c.want {
			t.Errorf("Expand(%q)\n got %q\nwant %q", c.in, got, c.want)
		}
	}
}

func TestExpandLeavesBareReferencesAndCodeAlone(t *testing.T) {
	in := "bare Q158 and #159 stay; `[[Q158]]` in a span stays; ``[[#159]]`` too\n" +
		"```\n[[Q158]]\n```\nafter the fence [[Q7]]"
	got, err := markup.Expand(in, world())
	if err != nil {
		t.Fatalf("refused: %v", err)
	}
	for _, kept := range []string{"bare Q158 and #159 stay", "`[[Q158]]` in a span", "``[[#159]]``", "```\n[[Q158]]\n```"} {
		if !strings.Contains(got, kept) {
			t.Errorf("expanded something it must leave: lost %q in %q", kept, got)
		}
	}
	if !strings.Contains(got, "after the fence [Q7](<https://matrix.to/#/!q:s/$seven?via=s>)") {
		t.Errorf("a token after a fenced block was not expanded: %q", got)
	}
}

func TestExpandRefusesTheWholeTextNamingTheToken(t *testing.T) {
	for _, in := range []string{
		"fine [[Q7]] then [[Q9999]]",
		"[[#404]]",
		"[[nobody/repo#1]]",
		"[[wiki words]]",
		"[[Q158|]]",
		"[[Q0]]",
		"[[Q-1]]",
		"[[#0]]",
	} {
		got, err := markup.Expand(in, world())
		if err == nil {
			t.Fatalf("Expand(%q) = %q, want a refusal", in, got)
		}
		if got != "" {
			t.Errorf("a refusal returned text %q: nothing may be sent", got)
		}
		var te *markup.TokenError
		if !errors.As(err, &te) || te.Token == "" || !strings.Contains(in, te.Token) {
			t.Errorf("Expand(%q) error %v does not name the token", in, err)
		}
	}
}

func TestAnOwnerWhoseNameStartsWithQIsAnIssueNotAQuestion(t *testing.T) {
	w := world()
	w.issues["Quick-org/x#5"] = "https://github.com/Quick-org/x/issues/5"
	got, err := markup.Expand("[[Quick-org/x#5]] and [[Q7x]]", w)
	if err == nil {
		t.Fatalf("[[Q7x]] expanded to %q, want a refusal: it is neither Q<number> nor owner/repo#N", got)
	}
	got, err = markup.Expand("[[Quick-org/x#5]]", w)
	if err != nil || got != "[Quick-org/x#5](<https://github.com/Quick-org/x/issues/5>)" {
		t.Errorf("Expand = %q, %v, want the issue link", got, err)
	}
}

func TestExpandRefusesBracketsAngleBracketsAndBackticksInTheWords(t *testing.T) {
	for _, in := range []string{
		"[[Q7|a](<http://x>) [b]]",
		"[[Q7|a<b]]",
		"[[Q7|a>b]]",
		"[[Q7|a`b]]",
	} {
		if got, err := markup.Expand(in, world()); err == nil {
			t.Errorf("Expand(%q) = %q, want a refusal: the words may not carry a link", in, got)
		}
	}
}

func TestAFenceClosesOnlyOnItsOwnLength(t *testing.T) {
	in := "````\n```\n[[Q9999]]\n````\nafter [[Q7]]\n~~~\n[[Q9999]]\n```\n[[Q9999]]\n~~~"
	got, err := markup.Expand(in, world())
	if err != nil {
		t.Fatalf("a token inside a longer fence was read: %v", err)
	}
	for _, kept := range []string{"````\n```\n[[Q9999]]\n````", "~~~\n[[Q9999]]\n```\n[[Q9999]]\n~~~"} {
		if !strings.Contains(got, kept) {
			t.Errorf("fenced code was changed: lost %q in %q", kept, got)
		}
	}
	if !strings.Contains(got, "after [Q7](<https://matrix.to/#/!q:s/$seven?via=s>)") {
		t.Errorf("the token after the fence was not expanded: %q", got)
	}
}

func TestALineOfBackticksWithBackticksAfterItIsNoFence(t *testing.T) {
	in := "``` code ``` and [[Q7]]\nthen [[Q7|again]]"
	got, err := markup.Expand(in, world())
	if err != nil {
		t.Fatalf("Expand refused: %v", err)
	}
	if strings.Contains(got, "[[") {
		t.Errorf("a token after an inline span written with three backticks was left unexpanded: %q", got)
	}
}

func TestExpandAsksTheResolverOnceForARepeatedToken(t *testing.T) {
	w := world()
	if _, err := markup.Expand("[[Q158]] [[Q158|again]] [[Q158]]", w); err != nil {
		t.Fatal(err)
	}
	if len(w.asked) != 1 {
		t.Errorf("asked %v: one lookup per distinct reference", w.asked)
	}
}

func TestExpandIsAFixedPoint(t *testing.T) {
	once, err := markup.Expand("[[Q158]] and [[#159]]", world())
	if err != nil {
		t.Fatal(err)
	}
	twice, err := markup.Expand(once, world())
	if err != nil || twice != once {
		t.Errorf("expanding the output again changed it or refused: %q, %v", twice, err)
	}
}

func TestHasTokensSeesATokenOutsideCodeOnly(t *testing.T) {
	if !markup.HasTokens("x [[Q7]]") || markup.HasTokens("x `[[Q7]]` Q7 #7") {
		t.Error("HasTokens must see a token outside code and none inside it")
	}
}
