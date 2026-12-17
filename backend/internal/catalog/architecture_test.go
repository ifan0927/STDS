package catalog_test

import (
	"testing"
)

// TestOperationsStayBehindTheFramework applies the rules in rules_test.go
// to every package of the module.
func TestOperationsStayBehindTheFramework(t *testing.T) {
	prog := load(t)
	applications, apis := 0, 0
	for _, mp := range prog.packages {
		p, err := prog.checkDir(mp)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case isFramework(p.path):
		case isApplicationLayer(p.path):
			applications++
		case layerOf(p.path) == "api":
			apis++
		}
		for _, f := range findings(p) {
			t.Error(f)
		}
	}
	if applications == 0 || apis == 0 {
		t.Fatalf("checked %d application and %d api packages; the check is not looking at the code", applications, apis)
	}
}

// TestEveryOperationIsRegistered ties the source to catalog.Operations:
// each place that builds a use case or an exempt operation must have run
// exactly once when the catalog built every service. A service missing
// from the catalog, or an operation built outside a constructor the
// catalog calls, breaks the count, so the permission and exemption tests
// cannot silently skip it.
func TestEveryOperationIsRegistered(t *testing.T) {
	prog := load(t)
	var total sites
	for _, mp := range prog.packages {
		p, err := prog.checkDir(mp)
		if err != nil {
			t.Fatal(err)
		}
		s := operationSites(p)
		total.useCases += s.useCases
		total.exempt += s.exempt
	}
	reg := operations()

	if total.useCases == 0 || total.exempt == 0 {
		t.Fatalf("found %d usecase.New and %d usecase.NewExempt in the source; the check is not looking at the code", total.useCases, total.exempt)
	}
	if total.useCases != len(reg.UseCases) {
		t.Errorf("the source builds use cases in %d places, but catalog.Operations registered %d: add the new service to internal/catalog, and build each use case exactly once in its constructor", total.useCases, len(reg.UseCases))
	}
	if total.exempt != len(reg.Exempt) {
		t.Errorf("the source builds exempt operations in %d places, but catalog.Operations registered %d", total.exempt, len(reg.Exempt))
	}
}
