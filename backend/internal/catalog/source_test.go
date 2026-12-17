package catalog_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

// This file loads the module's source with full type information, using
// only the standard library: `go list -export` compiles every package and
// names its export data, and go/types checks the packages under test from
// source against that export data.

// modulePackage is one non-test package of this module.
type modulePackage struct {
	ImportPath string
	Dir        string
	GoFiles    []string
	Deps       []string // every package it depends on, directly or not
}

// program is the loaded module.
type program struct {
	fset     *token.FileSet
	importer types.Importer
	packages []modulePackage
}

// checkedPackage is one package type-checked from source.
type checkedPackage struct {
	path  string
	fset  *token.FileSet
	files []*ast.File
	pkg   *types.Package
	info  *types.Info
}

var loadProgram = sync.OnceValues(func() (*program, error) {
	// The test runs in internal/catalog; the module root is two levels up.
	cmd := exec.Command("go", "list", "-export", "-deps", "-tags="+buildTags,
		"-json=ImportPath,Dir,GoFiles,Deps,Export,DepOnly", "./...")
	cmd.Dir = filepath.Join("..", "..")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w\n%s", err, stderr.String())
	}

	prog := &program{fset: token.NewFileSet()}
	exports := map[string]string{}
	dec := json.NewDecoder(bytes.NewReader(out))
	for dec.More() {
		var p struct {
			modulePackage
			Export  string
			DepOnly bool
		}
		if err := dec.Decode(&p); err != nil {
			return nil, fmt.Errorf("go list output: %w", err)
		}
		exports[p.ImportPath] = p.Export
		if !p.DepOnly {
			prog.packages = append(prog.packages, p.modulePackage)
		}
	}
	prog.importer = importer.ForCompiler(prog.fset, "gc", func(path string) (io.ReadCloser, error) {
		file := exports[path]
		if file == "" {
			return nil, fmt.Errorf("no export data for %q", path)
		}
		return os.Open(file)
	})
	return prog, nil
})

// load returns the module, failing the test when it cannot be loaded.
func load(t *testing.T) *program {
	t.Helper()
	prog, err := loadProgram()
	if err != nil {
		t.Fatal(err)
	}
	return prog
}

// checkDir type-checks one of the module's packages from its source files.
func (prog *program) checkDir(p modulePackage) (*checkedPackage, error) {
	var files []*ast.File
	for _, name := range p.GoFiles {
		f, err := parser.ParseFile(prog.fset, filepath.Join(p.Dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return prog.check(p.ImportPath, files)
}

// checkSource type-checks src as if it were the only file of the package
// at importPath. Violation samples use it to stand in any layer.
func (prog *program) checkSource(importPath, src string) (*checkedPackage, error) {
	f, err := parser.ParseFile(prog.fset, "sample.go", src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	return prog.check(importPath, []*ast.File{f})
}

func (prog *program) check(importPath string, files []*ast.File) (*checkedPackage, error) {
	info := &types.Info{
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
		Types:      map[ast.Expr]types.TypeAndValue{},
	}
	pkg, err := (&types.Config{Importer: prog.importer}).Check(importPath, prog.fset, files, info)
	if err != nil {
		return nil, fmt.Errorf("type-check %s: %w", importPath, err)
	}
	return &checkedPackage{path: importPath, fset: prog.fset, files: files, pkg: pkg, info: info}, nil
}
