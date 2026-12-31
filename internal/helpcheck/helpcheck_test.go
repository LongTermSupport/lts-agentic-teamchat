package helpcheck

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// fake answers help for every invocation but the ones bad names, by their joined arguments.
func fake(bad map[string]Result) Runner {
	return func(_ context.Context, _ string, args ...string) (Result, error) {
		if r, ok := bad[strings.Join(args, " ")]; ok {
			return r, nil
		}
		return Result{Stdout: "usage: tool"}, nil
	}
}

func TestCheckNamesEachInvocationThatDoesNotAnswerWithHelp(t *testing.T) {
	c := Command{Name: "tool", Verbs: [][]string{{"one"}, {"two", "sub"}}}
	got, err := Check(t.Context(), fake(map[string]Result{
		"one --help":  {Code: 2, Stderr: "unknown flag"},
		"two sub -h":  {Stdout: "usage: tool", Stderr: "noise"},
		"-h":          {Stdout: "did something else"},
		"one -h":      {},
		"two sub -hh": {Code: 1},
	}), "/bin/tool", c)
	if err != nil {
		t.Fatal(err)
	}
	var named []string
	for _, line := range got {
		named = append(named, strings.SplitN(line, ":", 2)[0])
	}
	want := []string{"tool -h", "tool one --help", "tool one -h", "tool two sub -h"}
	if !slices.Equal(named, want) {
		t.Errorf("findings %q, want %q", got, want)
	}
}

func TestCheckFailsWhenItCannotJudge(t *testing.T) {
	broken := errors.New("broken")
	run := func(context.Context, string, ...string) (Result, error) { return Result{}, broken }
	if _, err := Check(t.Context(), run, "/bin/tool", Command{Name: "tool", Verbs: [][]string{{"one"}}}); !errors.Is(err, broken) {
		t.Errorf("err %v", err)
	}
	if _, err := Check(t.Context(), fake(nil), "/bin/tool", Command{Name: "tool"}); err == nil {
		t.Error("a command with no verbs was judged")
	}
}

func TestDetectJudgesEveryCommandUnderCmd(t *testing.T) {
	cmds := fstest.MapFS{"tool/main.go": {}, "other/main.go": {}}
	listed := []Command{{Name: "tool", Verbs: [][]string{{"one"}}}}
	build := func(_ context.Context, name string) (string, error) { return "/bin/" + name, nil }
	got, err := Detect(t.Context(), cmds, listed, build, fake(nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !strings.HasPrefix(got[0], "other:") {
		t.Errorf("findings %q", got)
	}
}

func TestDetectFailsOnABuildAndOnAnEmptyTree(t *testing.T) {
	broken := errors.New("broken")
	listed := []Command{{Name: "tool", Verbs: [][]string{{"one"}}}}
	build := func(context.Context, string) (string, error) { return "", broken }
	if _, err := Detect(t.Context(), fstest.MapFS{"tool/main.go": {}}, listed, build, fake(nil)); !errors.Is(err, broken) {
		t.Errorf("err %v", err)
	}
	if _, err := Detect(t.Context(), fstest.MapFS{}, listed, build, fake(nil)); err == nil {
		t.Error("a tree with no command was judged")
	}
}

func TestCommandsListsEveryCommandWithItsVerbs(t *testing.T) {
	var names []string
	for _, c := range Commands() {
		names = append(names, c.Name)
		if len(c.Verbs) == 0 {
			t.Errorf("%s lists no verb", c.Name)
		}
	}
	if want := []string{"teamchat", "teamchat-admin", "teamchat-loadgen"}; !slices.Equal(names, want) {
		t.Errorf("commands %q", names)
	}
}
