// Package conventions checks repo-wide code conventions no linter covers.
package conventions

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// testName is TestFunctionName_Scenario_ExpectedOutcome: exactly three non-empty parts, none
// holding an underscore. Table-driven cases go in t.Run names, which this doesn't check.
var testName = regexp.MustCompile(`^Test[A-Z0-9][A-Za-z0-9]*_[A-Za-z0-9]+_[A-Za-z0-9]+$`)

func TestTestNames_EveryTopLevelTest_FollowsConvention(t *testing.T) {
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && isTest(fn) && !testName.MatchString(fn.Name.Name) {
				t.Errorf("%s: %s is not TestFunctionName_Scenario_ExpectedOutcome", fset.Position(fn.Pos()), fn.Name.Name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func isTest(fn *ast.FuncDecl) bool {
	if fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") || len(fn.Type.Params.List) != 1 {
		return false
	}
	star, ok := fn.Type.Params.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	switch x := star.X.(type) {
	case *ast.SelectorExpr:
		return x.Sel.Name == "T"
	case *ast.Ident: // a dot-imported testing
		return x.Name == "T"
	}
	return false
}
