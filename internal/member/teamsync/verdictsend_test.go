package teamsync

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/pkgexists"
)

// The class this guards (Plan 00003 Task 3.3): a seat's model verdict is its keeper's own word, posted
// by its link and by nothing the model can reach. A model verdict event built anywhere but the link's
// verdict loop is a second way for a verdict to reach the meta room, one that a seat's tools or a
// model could use to say ok for a seat that is below its floor. The one place that builds it is
// verdicts.go in this package; the one place outside proto that names its kind is the host's view,
// which reads it. The scan reads this module's Go sources, selectors and string literals alike, outside
// proto's own directory and its tests: it proves no Go route builds or names the kind, not that the
// tools and credentials a model holds have no other way to post one.
func TestNoSeatSendPathCarriesAVerdictEvent(t *testing.T) {
	pkgexists.Named(t,
		"github.com/LongTermSupport/lts-agentic-teamchat/proto",
		"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/teamsync",
		"github.com/LongTermSupport/lts-agentic-teamchat/internal/health/view",
	)
	root := filepath.Join("..", "..", "..")
	var uses verdictUses
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "untracked" || rel == "proto" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		return uses.scan(path, filepath.ToSlash(rel))
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(uses.builds)
	slices.Sort(uses.names)
	if len(uses.literals) != 0 {
		t.Errorf("the model verdict kind is written as a string in %v, want only proto's constant", uses.literals)
	}
	if want := []string{"internal/member/teamsync/verdicts.go"}; !slices.Equal(uses.builds, want) {
		t.Errorf("model verdict events are built in %v, want only %v", uses.builds, want)
	}
	if want := []string{"internal/health/view/verdicts.go"}; !slices.Equal(uses.names, want) {
		t.Errorf("the model verdict kind is named in %v, want only %v", uses.names, want)
	}
}

// verdictUses are the files that build a model verdict event, name its kind through proto, or write
// its kind as a string.
type verdictUses struct {
	builds, names, literals []string
}

// scan reads the Go file at path, known by rel, for those uses.
func (u *verdictUses) scan(path, rel string) error {
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return err
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.BasicLit:
			if x.Kind == token.STRING && strings.Contains(x.Value, "teamchat.model_verdict") {
				u.literals = append(u.literals, rel)
			}
		case *ast.SelectorExpr:
			switch x.Sel.Name {
			case "ModelVerdictContent":
				u.builds = append(u.builds, rel)
			case "KeyModelVerdict":
				u.names = append(u.names, rel)
			}
		}
		return true
	})
	return nil
}
