package catalog_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestApplicationExposesOnlyUseCases keeps every use case behind
// usecase.Execute, which performs the permission check. Application packages
// may export types, constants, variables, and New* constructors, but no other
// functions, no methods, and no struct fields of function type: those would
// let callers run business operations without the permission check.
func TestApplicationExposesOnlyUseCases(t *testing.T) {
	root := filepath.Join("..")
	framework := filepath.Join(root, "platform", "application", "usecase")

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		if !strings.Contains(filepath.ToSlash(path), "/application/") || strings.HasPrefix(path, framework) {
			return nil
		}
		checkApplicationFile(t, path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func checkApplicationFile(t *testing.T, path string) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			if !n.Name.IsExported() {
				return false
			}
			if n.Recv != nil {
				t.Errorf("%s: exported method %s; expose use cases as usecase.UseCase fields", fset.Position(n.Pos()), n.Name.Name)
			} else if !strings.HasPrefix(n.Name.Name, "New") {
				t.Errorf("%s: exported function %s; only New* constructors may be exported", fset.Position(n.Pos()), n.Name.Name)
			}
			return false
		case *ast.StructType:
			for _, f := range n.Fields.List {
				if _, isFunc := f.Type.(*ast.FuncType); !isFunc {
					continue
				}
				for _, name := range f.Names {
					if name.IsExported() {
						t.Errorf("%s: exported function field %s; expose use cases as usecase.UseCase fields", fset.Position(name.Pos()), name.Name)
					}
				}
			}
		}
		return true
	})
}
