package state

import (
	"context"
	"errors"
	"testing"
	"time"
)

// noSleep is a lock clock whose waits end at once.
type noSleep struct{}

func (noSleep) Sleep(context.Context, time.Duration) error { return nil }

type sample struct {
	V     int      `json:"v"`
	Names []string `json:"names"`
	Opt   *int64   `json:"opt,omitempty"`
}

func (s sample) check(c *rules) {
	c.need(s.Names != nil, "names is not a list")
}

func TestDecodeStrict(t *testing.T) {
	var s sample
	if err := decodeStrict("sample", []byte(`{"v":1,"names":["a"]}`), 64, &s, func(c *rules) { s.check(c) }); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		`{"v":1,"names":null}`,
		`{"v":1,"names":["a"],"opt":null}`,
		`{"v":1,"names":[1]}`,
		`{"v":1,"names":["a"],"NAMES":["b"]}`,
		`{"v":1,"names":["` + "\xff" + `"]}`,
		`{"v":1,"names":["a"]}x`,
		`{"v":1,"names":["a","a","a","a","a","a","a","a","a","a","a","a","a","a","a","a","a","a","a","a"]}`,
	} {
		var got sample
		err := decodeStrict("sample", []byte(bad), 64, &got, func(c *rules) { got.check(c) })
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("decodeStrict(%q) = %v, want ErrInvalid", bad, err)
		}
	}
}

// Issue 173: a file the package wrote is the bytes marshal gives, and re-encoding what was decoded
// from it gives the same bytes, so the decode need not parse them a second time to know it. The same
// document with a space in front is read the long way, and costs more.
func TestAFileInTheCanonicalFormIsNotParsedAgainToBeChecked(t *testing.T) {
	n := int64(7)
	canonical, err := marshal(sample{V: 1, Names: []string{"alpha", "beta", "gamma", "delta"}, Opt: &n})
	if err != nil {
		t.Fatal(err)
	}
	spaced := append([]byte(" "), canonical...)
	allocs := func(data []byte) float64 {
		t.Helper()
		return testing.AllocsPerRun(50, func() {
			var s sample
			if err := decodeStrict("sample", data, 256, &s, func(c *rules) { s.check(c) }); err != nil {
				t.Fatal(err)
			}
		})
	}
	if short, long := allocs(canonical), allocs(spaced); short >= long {
		t.Fatalf("the canonical form allocates %v times, the spaced form %v: the canonical form must skip the second parse", short, long)
	}
}

func TestADocumentNotInTheCanonicalFormIsStillComparedByValue(t *testing.T) {
	for _, bad := range []string{
		` {"v":1,"names":null}`,
		`{"names":["a"],"v":1,"opt":null}`,
		`{"v":1,"names":["a"],"Opt":3}`,
	} {
		var s sample
		if err := decodeStrict("sample", []byte(bad), 256, &s, func(c *rules) { s.check(c) }); !errors.Is(err, ErrInvalid) {
			t.Errorf("decodeStrict(%q) = %v, want ErrInvalid", bad, err)
		}
	}
	var s sample
	spelt := ` { "names" : ["a"] , "v" : 1 } `
	if err := decodeStrict("sample", []byte(spelt), 256, &s, func(c *rules) { s.check(c) }); err != nil {
		t.Fatalf("a document spelt another way that means the same value is read: %v", err)
	}
}

func TestRulesKeepTheFirst(t *testing.T) {
	c := &rules{}
	c.need(true, "one")
	c.need(false, "two")
	c.need(false, "three")
	if c.rule != "two" {
		t.Fatalf("rule = %q", c.rule)
	}
}

func TestInvalidErrorIs(t *testing.T) {
	err := error(&InvalidError{File: "f", Code: CodeSchema, Rule: "r"})
	if !errors.Is(err, ErrInvalid) || errors.Is(err, ErrFull) || err.Error() != "state: f is invalid (schema): r" {
		t.Fatalf("InvalidError = %v", err)
	}
}
