package catalog_test

import (
	"go/constant"
	"go/types"
	"regexp"
	"slices"
	"testing"

	"stds/backend/internal/catalog"
	"stds/backend/internal/platform/domain"
)

var codeID = regexp.MustCompile(`^(platform|billing|leasing|scrivener)\.[a-z][a-z0-9_]*$`)

// TestErrorCodes guards the central code list: IDs are well formed and
// unique, and every code has a kind and a message.
func TestErrorCodes(t *testing.T) {
	codes := catalog.ErrorCodes()
	if len(codes) == 0 {
		t.Fatal("no error codes registered")
	}
	seen := map[string]bool{}
	for _, c := range codes {
		if !codeID.MatchString(c.ID()) {
			t.Errorf("code %q: id must be <module>.<snake_case>", c.ID())
		}
		if seen[c.ID()] {
			t.Errorf("code %q defined twice", c.ID())
		}
		seen[c.ID()] = true
		if !slices.Contains(domain.Kinds(), c.Kind()) {
			t.Errorf("code %q: unknown kind %d", c.ID(), c.Kind())
		}
		if c.Message() == "" {
			t.Errorf("code %q: message is empty", c.ID())
		}
	}
}

// TestKindsListsEveryKind ties domain.Kinds to the Kind constants, so a new
// kind cannot be left out of the HTTP status check in the api package.
func TestKindsListsEveryKind(t *testing.T) {
	prog := load(t)
	var consts []domain.Kind
	for _, mp := range prog.packages {
		if mp.ImportPath != platformDomain {
			continue
		}
		p, err := prog.checkDir(mp)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range p.pkg.Scope().Names() {
			k, ok := p.pkg.Scope().Lookup(name).(*types.Const)
			if !ok || types.TypeString(k.Type(), nil) != platformDomain+".Kind" {
				continue
			}
			v, _ := constant.Int64Val(k.Val())
			consts = append(consts, domain.Kind(v))
		}
	}
	listed := domain.Kinds()
	slices.Sort(consts)
	slices.Sort(listed)
	if len(consts) == 0 || !slices.Equal(consts, listed) {
		t.Errorf("Kind constants %v, domain.Kinds() %v: list every kind", consts, listed)
	}
}
