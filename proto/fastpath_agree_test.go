package proto

import "testing"

// agree holds Parse, with its plain-string fast path, to the general path on one document: both
// accept or both refuse, a refusal has the same text (which names its rule and byte offset), and an
// accepted value is the same value (issue 173).
func agree(t *testing.T, data []byte) {
	t.Helper()
	got, gotErr := Parse(data)
	want, wantErr := parseWith(data, false)
	if (gotErr == nil) != (wantErr == nil) {
		t.Fatalf("%q: the fast path says %v, the general path says %v", data, gotErr, wantErr)
	}
	if gotErr != nil {
		if gotErr.Error() != wantErr.Error() {
			t.Fatalf("%q: the fast path refuses with %q, the general path with %q", data, gotErr, wantErr)
		}
		return
	}
	if !got.Equal(want) {
		t.Fatalf("%q: the fast path reads %v, the general path reads %v", data, got, want)
	}
}

// hostileDocuments are whole documents, the strings inside objects and arrays as keys and as values,
// each built to sit at an edge of the fast path's range (printable ASCII with no escape) or beyond
// it: invalid UTF-8 in a value and in a key, a continuation byte alone, every control byte's edge,
// DEL, lone and paired surrogate escapes, an unclosed string at the end of a document and in the
// middle of one, half escapes, a non-canonical spelling (space, newline, an escaped plain letter),
// and bytes after the document.
var hostileDocuments = []string{
	`{"a":"plain"}`, `["a","b","c"]`, `{"k":"v","k2":["x","y"]}`,
	"{\"a\xffb\":1}", "{\"k\":\"x\xffy\"}", "[\"\x80\"]", "[\"a\xc3\"]", "{\"k\":\"\xc3\xa9\"}",
	"[\"\x00\"]", "[\"\x1f\"]", "[\"\x20\"]", "[\"x\x7fy\"]", "{\"k\":\"\x7f\"}",
	`["\ud800"]`, `["\udc00x"]`, `["\ud83d\ude00"]`, `["\ud83dx"]`, `{"\ud800":1}`,
	`{"a":"unclosed`, `["ok","unclosed`, `{"a":"x","b":"y`, `["half\`, `["\u12"]`, `["\q"]`, `["a\u0041"]`,
	` {"a":"b"}`, "{\"a\" :\n\"b\"}", `{"\u0061":"b"}`, `{"a":"b"} `, `{"a":"b"}x`, `"x"y`, `"x""y"`,
	`{"a":"b","a":"c"}`, `{"a":"b","\u0061":"c"}`, ``, `"`, `"\"`, `["` + "\x01" + `"]`,
}

// The seeds run under plain go test, so a fast path that accepted, refused or read anything of
// these differently from the general path fails the build.
func FuzzTheFastPathAgreesWithTheGeneralOneOnWholeDocuments(f *testing.F) {
	for _, doc := range hostileDocuments {
		f.Add([]byte(doc))
	}
	f.Fuzz(func(t *testing.T, data []byte) { agree(t, data) })
}
