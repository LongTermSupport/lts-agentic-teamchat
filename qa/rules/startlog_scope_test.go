package rules

import (
	"bytes"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// markerCounts is what the markers of a start-path package number: its functions declared out of the
// start path and its files declared out. Widening the scope of what is out is a decision, and a count
// that moves with no one having pinned it anew is the alarm.
type markerCounts struct{ funcs, files int }

// pinnedMarkers are the markers each start-path package holds. A marker added or removed is a change
// to this table, reviewed with its reason beside it.
var pinnedMarkers = map[string]markerCounts{
	linkPkg:           {funcs: 67, files: 8},
	teamchatEnginePkg: {funcs: 11, files: 40},
}

// goFilesOf is the non-test .go files of the package at pkg, by name.
func goFilesOf(t *testing.T, pkg string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join("..", "..", filepath.FromSlash(pkg)))
	if err != nil {
		t.Fatalf("a start-path package cannot be read (renamed or moved?): %v", err)
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() && strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			out = append(out, name)
		}
	}
	return out
}

// parseMarkers is the markers of the Go source src.
func parseMarkers(t *testing.T, src string) startMarkers {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "src.go", src, parser.ParseComments)
	if err != nil {
		t.Fatalf("the source does not parse: %v", err)
	}
	return markersOf(f)
}

// startPathFileMarkers is the markers of each non-test file of pkg, by file name.
func startPathFileMarkers(t *testing.T, pkg string) map[string]startMarkers {
	t.Helper()
	out := map[string]startMarkers{}
	for _, name := range goFilesOf(t, pkg) {
		path := filepath.Join("..", "..", filepath.FromSlash(pkg), name)
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("a start-path file does not parse: %v", err)
		}
		out[name] = markersOf(f)
	}
	return out
}

// Every function of the start-path packages is judged unless the code declares it out. A marker
// that is malformed, has no reason, stands where it is not read, or is redundant (a function
// marker in a file already declared out) is an error, never a silent widening of what is out.
func TestEveryStartPathMarkerIsWellFormed(t *testing.T) {
	for pkg := range pinnedMarkers {
		for name, m := range startPathFileMarkers(t, pkg) {
			id := pkg + "/" + name
			if m.file != nil && m.file.reason == "" {
				t.Errorf("%s: //startpath:out-file has no reason", id)
			}
			for fd, fm := range m.funcs {
				if fm.reason == "" {
					t.Errorf("%s: //startpath:out on %s has no reason", id, fd.Name.Name)
				}
				if m.file != nil {
					t.Errorf("%s: //startpath:out on %s is redundant, the file is out", id, fd.Name.Name)
				}
			}
			for _, s := range m.stray {
				t.Errorf("%s: %q is malformed or stands where it is not read (a function's doc comment for //startpath:out, before the first declaration for //startpath:out-file)", id, s.text)
			}
		}
	}
}

// A marker is read only in the non-test files of the start-path packages: anywhere else it would
// declare nothing out and look as if it did.
func TestStartPathMarkersAreOnlyInTheStartPathPackages(t *testing.T) {
	onPath := map[string]bool{}
	for pkg := range pinnedMarkers {
		for _, name := range goFilesOf(t, pkg) {
			onPath[filepath.ToSlash(filepath.Join(pkg, name))] = true
		}
	}
	seen := 0
	err := filepath.WalkDir(moduleRoot, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, relErr := filepath.Rel(moduleRoot, p)
		if relErr != nil {
			return relErr
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || rel == "qa" || rel == "untracked") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") {
			return nil
		}
		src, readErr := os.ReadFile(p)
		if readErr != nil {
			return readErr
		}
		if bytes.Contains(src, []byte("//startpath:")) {
			seen++
			if !onPath[rel] {
				t.Errorf("%s holds a //startpath: marker and is no non-test file of a start-path package", rel)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("the module cannot be walked: %v", err)
	}
	if seen == 0 {
		t.Fatal("no file with a //startpath: marker was found")
	}
}

// What is out of the start path is a count, pinned: a marker added or removed changes it, and the
// change is made here, in the same diff as the marker and its reason.
func TestStartPathMarkerCountsArePinned(t *testing.T) {
	for pkg, want := range pinnedMarkers {
		var got markerCounts
		for _, m := range startPathFileMarkers(t, pkg) {
			got.funcs += len(m.funcs)
			if m.file != nil {
				got.files++
			}
		}
		if got != want {
			t.Errorf("%s holds %d function markers and %d file markers, pinned at %d and %d", pkg, got.funcs, got.files, want.funcs, want.files)
		}
	}
}

// The reading of a marker: a function's doc comment line, with its reason, and a file's line before
// its first declaration; anything else that starts //startpath: is stray.
func TestMarkersAreRead(t *testing.T) {
	m := parseMarkers(t, `package p

//startpath:out-file nothing left to reach

// held is out.
//
//startpath:out the end, with an error nowhere to go
func held() {}

//startpath:out
func bare() {}

//startpath:out-file after a declaration
func misplaced() {}

// in a body, not a doc comment.
func body() {
	//startpath:out in a body
}

//startpath:outt a kind that is no kind
func unknown() {}

//startpath:out-file in a function's doc comment
func filemark() {}
`)
	if m.file == nil || m.file.reason != "nothing left to reach" {
		t.Errorf("file marker = %+v", m.file)
	}
	reasons := map[string]string{}
	for fd, fm := range m.funcs {
		reasons[fd.Name.Name] = fm.reason
	}
	if len(reasons) != 2 || reasons["held"] != "the end, with an error nowhere to go" || reasons["bare"] != "" {
		t.Errorf("function markers = %v", reasons)
	}
	var stray []string
	for _, s := range m.stray {
		stray = append(stray, s.text)
	}
	for _, want := range []string{
		"//startpath:out-file after a declaration",
		"//startpath:out in a body",
		"//startpath:outt a kind that is no kind",
		"//startpath:out-file in a function's doc comment",
	} {
		if !slices.Contains(stray, want) {
			t.Errorf("stray markers = %q, want %q among them", stray, want)
		}
	}
}

// A function with no marker is judged: the code declares nothing out for it.
func TestAFunctionWithNoMarkerIsJudged(t *testing.T) {
	m := parseMarkers(t, "package p\n\n// plain.\nfunc plain() {}\n")
	if m.file != nil || len(m.funcs) != 0 || len(m.stray) != 0 {
		t.Errorf("markers = %+v, want none", m)
	}
}
