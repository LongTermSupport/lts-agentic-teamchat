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
	var builds, names, literals []string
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
		f, parseErr := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if parseErr != nil {
			return parseErr
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if lit, isLit := n.(*ast.BasicLit); isLit && lit.Kind == token.STRING && strings.Contains(lit.Value, "teamchat.model_verdict") {
				literals = append(literals, filepath.ToSlash(rel))
			}
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch sel.Sel.Name {
			case "ModelVerdictContent":
				builds = append(builds, filepath.ToSlash(rel))
			case "KeyModelVerdict":
				names = append(names, filepath.ToSlash(rel))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(builds)
	slices.Sort(names)
	if len(literals) != 0 {
		t.Errorf("the model verdict kind is written as a string in %v, want only proto's constant", literals)
	}
	if want := []string{"internal/member/teamsync/verdicts.go"}; !slices.Equal(builds, want) {
		t.Errorf("model verdict events are built in %v, want only %v", builds, want)
	}
	if want := []string{"internal/health/view/verdicts.go"}; !slices.Equal(names, want) {
		t.Errorf("the model verdict kind is named in %v, want only %v", names, want)
	}
}
