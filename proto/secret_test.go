package proto

import (
	"strings"
	"testing"
)

// ownSample is a made-up member token for the own-token check.
var ownSample = strings.Join([]string{"syt", "dGVzdA", "abcdefghijklmnopqrst", "0aBcDe"}, "_")

func TestSecretShapes(t *testing.T) {
	shapes := []struct{ name, text string }{
		{"private-key", strings.Repeat("-", 5) + "BEGIN OPENSSH PRIVATE" + " KEY" + strings.Repeat("-", 5)},
		{"github-token", "it is ghp_" + strings.Repeat("a", 30)},
		{"github-pat", "github_pat_" + strings.Repeat("A_", 10)},
		{"aws-access-key-id", "key AKIA" + strings.Repeat("Z", 16) + "."},
		{"slack-token", "xoxb-" + strings.Repeat("0", 10)},
		{"sk-api-key", "sk-" + strings.Repeat("x", 20)},
		{"google-api-key", "AIza" + strings.Repeat("0", 35)},
		{"jwt", "eyJhbGciOiJI.eyJzdWIiOiIx.SflKxwRJSMeK"},
		{"bearer", "Authorization: Bearer " + strings.Repeat("a", 16)},
		{"ansible-vault", "$ANSIBLE_VAULT;1.1;AES256"},
		{"url-credentials", "https://user:pass@example.com/"},
		{"credential-assignment", "pass" + `word = "hunter2hunter2"`},
	}
	if len(shapes) != len(secretPatterns) {
		t.Fatalf("%d patterns", len(secretPatterns))
	}
	for _, s := range shapes {
		if got, found := SecretShape(s.text, ""); !found || got != s.name {
			t.Errorf("SecretShape(%q) = %q, %v; want %q", s.text, got, found, s.name)
		}
	}
}

// Issue 126: a repository's setting pairs, written name=value with a boolean, a number or a plain
// word as the value, are not a credential, even when the name holds a keyword as a part. The
// screen is unchanged: this pins what it already does, beside TestSecretShapes, which keeps the
// real shapes flagged.
func TestSettingPairsAreNotSecrets(t *testing.T) {
	for _, text := range []string{
		"allow_squash_merge=false",
		"allow_squash_merge=false allow_merge_commit=true delete_branch_on_merge=true",
		"secret_scanning=enabled",
		"secret_scanning_push_protection=disabled",
		"token_count=3",
		"token_limit=plain_word_value",
		"the settings are allow_auto_merge=false and allow_rebase_merge=false",
	} {
		if shape, found := SecretShape(text, ""); found {
			t.Errorf("SecretShape(%q) = %q; a setting pair is not a secret", text, shape)
		}
	}
}

func TestSecretShapeBoundariesAreUnicode(t *testing.T) {
	nbsp := string(rune(0xa0))
	ideographicSpace := string(rune(0x3000))
	cases := map[string]bool{
		"xghp_" + strings.Repeat("a", 30):                     false, // ASCII word character before
		"éghp_" + strings.Repeat("a", 30):                     false, // a letter outside ASCII is a word character
		"٣ghp_" + strings.Repeat("a", 30):                     false, // so is a digit outside ASCII
		"·ghp_" + strings.Repeat("a", 30):                     true,  // punctuation is not
		"xghp_a ghp_" + strings.Repeat("a", 30):               true,  // a later match after a refused one
		"bearer" + nbsp + strings.Repeat("a", 16):             true,  // \s holds no-break space
		"bearer" + ideographicSpace + strings.Repeat("a", 16): true,
		"AKIA" + strings.Repeat("Z", 16) + "é":                false, // word character after
		"AKIA" + strings.Repeat("Z", 16) + "Z":                false,
		"plain prose about tokens and passwords":              false,
		"token: short":                                        false,
		"api_key" + nbsp + "=" + nbsp + "abcdefgh12":          true,
	}
	for text, want := range cases {
		if _, found := SecretShape(text, ""); found != want {
			t.Errorf("SecretShape(%q) found = %v, want %v", text, found, want)
		}
	}
}

func TestSecretOwnToken(t *testing.T) {
	if got, found := SecretShape("here: "+ownSample+" ok", ownSample); !found || got != "own-token" {
		t.Fatalf("own token = %q, %v", got, found)
	}
	if _, found := SecretShape("nothing here", ownSample); found {
		t.Fatal("found a token in plain text")
	}
}

// Issue 66: a value that only refers to a secret, or stands for one, is not one.
func TestReferencesAndPlaceholdersAreNotSecrets(t *testing.T) {
	for _, text := range []string{
		"tok" + "en=$GITHUB_TOKEN",
		"tok" + "en: ${TokenName2},",
		"api_" + "key=$api_key_name.",
		"TOK" + "EN=<token-name>",
		"run `ccy --tok" + "en=<name_here>` first",
		"sec" + "ret={secret_name}",
		"sec" + "ret={{secret_name}})",
		"ccy --update-tok" + "en=team_label",
		`fmt.Print("Your tok` + `en:\r\n\x1b[32m" + v)`,
		`tok` + `en: \n\033[0;1m\n`,
		"(--delete-tok" + "en=work-laptop)",
	} {
		if shape, found := SecretShape(text, ""); found {
			t.Errorf("SecretShape(%q) = %q; it holds no value", text, shape)
		}
	}
}

// Each of these could be a real value, so each stays refused.
func TestAValueThatCouldBeRealIsStillRefused(t *testing.T) {
	for _, text := range []string{
		"tok" + "en=$Hunter2x9q",
		"tok" + "en=$abc123defg",
		`tok` + `en:\r\n\x1b[32mZx9Qk2Lm77`,
		`tok` + `en: \x5a\x78\x39\x51`,
		`tok` + `en: \nabcdefgh`,
		"pass" + "word=$uperman",
		"pass" + "word=$ecretword.",
		"tok" + "en=${TOKEN}Zx9Qk2Lm",
		"tok" + "en=<name>Zx9Qk2Lm",
		"tok" + "en=<Zx9Qk2Lm77>",
		"tok" + "en=$TOKEN_A,Zx9Qk2Lm",
		"tok" + "en=team_label",
		"pass" + "word=correct_horse_battery",
		"ccy --pass" + "word=correct_horse_battery",
		"ccy --tok" + "en=abcd1234efgh",
		"ccy --tok" + "en=Team_Label",
		"ccy --update-tok" + "en=personally",
		"ccy x--update-tok" + "en=team_label",
		"ccy --tok" + "en=correct-horse-battery",
		"ccy --auth-tok" + "en=correct-horse-battery",
		"ccy --api-tok" + "en=team_label",
		"tok" + "en=team_label then tok" + "en=$GITHUB_TOKEN",
		"tok" + "en=$GITHUB_TOKEN then tok" + "en=Zx9Qk2Lm77",
	} {
		if _, found := SecretShape(text, ""); !found {
			t.Errorf("SecretShape(%q) found nothing", text)
		}
	}
}

func TestSecretLineNamesTheRuleAndTheLine(t *testing.T) {
	for _, c := range []struct {
		text, token, rule string
		line              int
	}{
		{"one\ntwo\nit is ghp_" + strings.Repeat("a", 30), "", "github-token", 3},
		{"ghp_" + strings.Repeat("a", 30), "", "github-token", 1},
		{"one\nhere: " + ownSample, ownSample, "own-token", 2},
		{"tok" + "en=$GITHUB_TOKEN\ntok" + "en=Zx9Qk2Lm77", "", "credential-assignment", 2},
	} {
		rule, line, found := SecretLine(c.text, c.token)
		if !found || rule != c.rule || line != c.line {
			t.Errorf("SecretLine = %q, %d, %v; want %q, %d", rule, line, found, c.rule, c.line)
		}
	}
	if rule, line, found := SecretLine("nothing", ""); found || rule != "" || line != 0 {
		t.Errorf("SecretLine of plain text = %q, %d, %v", rule, line, found)
	}
}
