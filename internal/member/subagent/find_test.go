package subagent

import (
	"errors"
	"slices"
	"testing"
)

func verbsOf(t *testing.T, text string) []string {
	t.Helper()
	invs, err := Find(text)
	if err != nil {
		t.Fatalf("Find(%q): %v", text, err)
	}
	var out []string
	for _, i := range invs {
		out = append(out, i.Binary+":"+join(i.Verb))
	}
	return out
}

func join(w []string) string {
	s := ""
	for i, x := range w {
		if i > 0 {
			s += " "
		}
		s += x
	}
	return s
}

// Each form that runs teamchat is found, however it is reached.
func TestFindReachesEveryFormThatRunsTeamchat(t *testing.T) {
	rows := []struct{ name, text, want string }{
		{"bare", `teamchat say --to x`, "teamchat:say"},
		{"by path", `/opt/kit/bin/teamchat say --to x`, "teamchat:say"},
		{"env", `env FOO=1 teamchat ping --to x`, "teamchat:ping"},
		{"env with a flag", `env -i teamchat ping`, "teamchat:ping"},
		{"command", `command teamchat report`, "teamchat:report"},
		{"exec", `exec teamchat report`, "teamchat:report"},
		{"nohup", `nohup teamchat say`, "teamchat:say"},
		{"time", `time teamchat say`, "teamchat:say"},
		{"nice", `nice -n 5 teamchat say`, "teamchat:say"},
		{"timeout", `timeout 5 teamchat say`, "teamchat:say"},
		{"and", `ls && teamchat say`, "teamchat:say"},
		{"or", `false || teamchat say`, "teamchat:say"},
		{"sequence", `ls; teamchat say`, "teamchat:say"},
		{"pipe", `echo hi | teamchat say`, "teamchat:say"},
		{"subshell", `(teamchat say)`, "teamchat:say"},
		{"command substitution", `echo $(teamchat say)`, "teamchat:say"},
		{"backticks", "echo `teamchat say`", "teamchat:say"},
		{"bash -c", `bash -c 'teamchat say --to x'`, "teamchat:say"},
		{"sh -c nested", `sh -c "bash -c 'teamchat say'"`, "teamchat:say"},
		{"eval", `eval teamchat say`, "teamchat:say"},
		{"xargs", `echo x | xargs teamchat say`, "teamchat:say"},
		{"find exec", `find . -exec teamchat say {} \;`, "teamchat:say"},
		{"a two-word verb", `teamchat seat handle --team x`, "teamchat:seat handle"},
		{"admin", `teamchat-admin apply`, "teamchat-admin:apply"},
		{"loadgen", `teamchat-loadgen --n 5`, "teamchat-loadgen:--n"},
		{"a quoted name", `"teamchat" say`, "teamchat:say"},
		{"a function body", `f() { teamchat say; }; f`, "teamchat:say"},
		{"an if", `if true; then teamchat say; fi`, "teamchat:say"},
		{"a heredoc to a shell", "bash <<'EOF'\nteamchat say\nEOF", "teamchat:say"},
		{"a here-string to a shell", `bash <<< 'teamchat say'`, "teamchat:say"},
		{"a backslash in the name", `t\eamchat say hi`, "teamchat:say"},
		{"a backslash before the verb", `teamchat s\ay hi`, "teamchat:say"},
		{"bash -ce", `bash -ce 'teamchat say'`, "teamchat:say"},
		{"bash -ec", `bash -ec 'teamchat say'`, "teamchat:say"},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			got := verbsOf(t, r.text)
			if !slices.Contains(got, r.want) {
				t.Fatalf("Find(%q) = %v, want it to hold %q", r.text, got, r.want)
			}
		})
	}
}

// Words that only mention teamchat run nothing.
func TestFindIgnoresMentions(t *testing.T) {
	for _, text := range []string{
		`grep 'teamchat say' notes.txt`,
		`echo teamchat say`,
		`ls # teamchat say`,
		`cat teamchat.go`,
		`git commit -m "the teamchat say verb"`,
		`ls /tmp/teamchat/`,
		`echo teamchat-admin`,
	} {
		if got := verbsOf(t, text); len(got) != 0 {
			t.Errorf("Find(%q) = %v, want none", text, got)
		}
	}
}

// A text that names teamchat and cannot be judged is an error, never a pass.
func TestFindFailsClosedOnWhatItCannotRead(t *testing.T) {
	for _, text := range []string{
		`teamchat say "unterminated`,
		`$(echo teamchat) say`,
		`"$BIN" say # teamchat`,
		`t=teamchat; $t say`,
	} {
		if _, err := Find(text); !errors.Is(err, ErrUnjudgeable) {
			t.Errorf("Find(%q) = %v, want ErrUnjudgeable", text, err)
		}
	}
}

// A text that does not name teamchat is never an error, whatever it is.
func TestFindLeavesUnrelatedTextAlone(t *testing.T) {
	for _, text := range []string{`ls "unterminated`, `echo $((`, `$cmd arg`, `${x} y`} {
		invs, err := Find(text)
		if err != nil || len(invs) != 0 {
			t.Errorf("Find(%q) = %v, %v", text, invs, err)
		}
	}
}
