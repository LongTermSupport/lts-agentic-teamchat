package proto

import (
	"strings"
	"testing"
)

// Issue 173: the strict parser runs on every member file read and every store write, so what it
// allocates is paid on each. A string with nothing to unescape is the common case and is one
// allocation, the string itself; an escape allocates nothing of its own.

func allocsOfParse(t *testing.T, doc string) float64 {
	t.Helper()
	data := []byte(doc)
	if _, err := Parse(data); err != nil {
		t.Fatalf("Parse(%q): %v", doc, err)
	}
	return testing.AllocsPerRun(50, func() {
		if _, err := Parse(data); err != nil {
			t.Fatal(err)
		}
	})
}

func TestAPlainStringIsParsedWithoutGrowingABuffer(t *testing.T) {
	plain := `"` + strings.Repeat("abcdefghij", 40) + `"`
	if got := allocsOfParse(t, plain); got > 1 {
		t.Fatalf("a 400-byte plain string allocates %v times, want 1 (the string itself): no buffer may grow under it", got)
	}
}

func TestAnEscapeAllocatesNothingOfItsOwn(t *testing.T) {
	without := allocsOfParse(t, `"abcdef"`)
	with := allocsOfParse(t, `"ab\n\t\"\\\/\b\f\rcd"`)
	if with > without+1 {
		t.Fatalf("a string of nine escapes allocates %v times, the same length without one %v: an escape must not build a table", with, without)
	}
}

func TestTheFastPathOfAStringAgreesWithTheGeneralOne(t *testing.T) {
	for _, doc := range []string{
		`""`, `"a"`, `"plain ascii, with spaces and 123"`, `"é"`, `"日本語"`, `"a\u00e9b"`, `"\ud83d\ude00"`,
		`"tab\there"`, `"quote\"inside"`, `"back\\slash"`, `"x` + "\x01" + `y"`, `"bad` + "\xff" + `utf8"`,
		`"lone\ud83d"`, `"lone\ude00"`, `"unterminated`, `"esc\`, `"\q"`, `"\u12"`, `"mixed é and \n escape"`,
	} {
		got, gotErr := Parse([]byte(doc))
		want, wantErr := parseGeneral([]byte(doc))
		if (gotErr == nil) != (wantErr == nil) {
			t.Fatalf("%q: error %v, the general path says %v", doc, gotErr, wantErr)
		}
		if gotErr != nil {
			if gotErr.Error() != wantErr.Error() {
				t.Fatalf("%q: error %q, the general path says %q", doc, gotErr, wantErr)
			}
			continue
		}
		if !got.Equal(want) {
			t.Fatalf("%q: parsed %v, the general path says %v", doc, got, want)
		}
	}
}

// parseGeneral is Parse with the plain-string fast path off: the oracle the fast path is held to.
func parseGeneral(data []byte) (Value, error) {
	return parseWith(data, false)
}
