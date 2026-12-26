package catalog_test

import (
	"go/ast"
	"go/types"
	"reflect"
	"strings"
	"testing"
)

func TestLEASE_024_RoomTransitionTable(t *testing.T) {
	prog := load(t)
	for _, mp := range prog.packages {
		if mp.ImportPath != modulePath+"/internal/leasing/domain" {
			continue
		}
		p, err := prog.checkDir(mp)
		if err != nil {
			t.Fatal(err)
		}
		tables, findings := stateMachines(p)
		want := map[string][]string{"Rentable": {"RoomInactive"}, "RoomInactive": {"Rentable"}}
		if got := tables["roomTransitions"]; !reflect.DeepEqual(got, want) {
			t.Errorf("roomTransitions = %v, want %v (findings: %v)", got, want, findings)
		}
		return
	}
	t.Fatal("leasing domain package missing")
}

func TestLEASE_024_RoomStateNames(t *testing.T) {
	_, section, found := strings.Cut(stateDiagramsBody(), "## internal/leasing/domain.roomTransitions\n")
	section, _, _ = strings.Cut(section, "```\n")
	if !found || !strings.Contains(section, `state "可出租" as s_Rentable`) ||
		!strings.Contains(section, `state "已停用" as s_RoomInactive`) ||
		!strings.Contains(section, "s_Rentable --> s_RoomInactive") || !strings.Contains(section, "s_RoomInactive --> s_Rentable") {
		t.Errorf("missing room state names or transitions in:\n%s", section)
	}
}

// Identical results for today's two states cannot detect two independent
// sets of rules. Check the same direct calls used for property transitions.
func TestLEASE_024_SharedRoomTransitions(t *testing.T) {
	const leasing = modulePath + "/internal/leasing/"
	prog := load(t)
	const predicate = "(" + leasing + "domain.RoomStatus).CanTransitionTo"
	for _, tc := range []struct{ pkg, caller, target string }{
		{"domain", predicate, leasing + "domain.roomTransitions"},
		{"application", leasing + "application.roomActions", predicate},
		{"application", "(" + leasing + "application.roomCases).changeRoomStatus", predicate},
	} {
		for _, mp := range prog.packages {
			if mp.ImportPath != leasing+tc.pkg {
				continue
			}
			p, err := prog.checkDir(mp)
			if err != nil {
				t.Fatal(err)
			}
			if !roomTransitionReference(p, tc.caller, tc.target) {
				t.Errorf("%s must use %s", tc.caller, tc.target)
			}
		}
	}
}

func roomTransitionReference(p *checkedPackage, caller, target string) bool {
	for _, file := range p.files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || p.info.Defs[fn.Name].(*types.Func).FullName() != caller {
				continue
			}
			for n := range ast.Preorder(fn.Body) {
				switch x := n.(type) {
				case *ast.IndexExpr:
					if id, ok := x.X.(*ast.Ident); ok && p.path+"."+id.Name == target && p.info.Uses[id] == p.pkg.Scope().Lookup(id.Name) {
						return true
					}
				case *ast.CallExpr:
					if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
						if method, ok := p.info.Uses[sel.Sel].(*types.Func); ok && method.FullName() == target {
							return true
						}
					}
				}
			}
		}
	}
	return false
}
