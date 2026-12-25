package catalog_test

import (
	"reflect"
	"strings"
	"testing"
)

func TestLEASE_013_PropertyTransitionTable(t *testing.T) {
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
		want := map[string][]string{"Managed": {"Ended"}, "Ended": {"Managed"}}
		if got := tables["propertyTransitions"]; !reflect.DeepEqual(got, want) {
			t.Errorf("propertyTransitions = %v, want %v (findings: %v)", got, want, findings)
		}
		return
	}
	t.Fatal("leasing domain package missing")
}

func TestLEASE_013_PropertyStateNames(t *testing.T) {
	_, section, found := strings.Cut(stateDiagramsBody(), "## internal/leasing/domain.propertyTransitions\n")
	section, _, _ = strings.Cut(section, "```\n")
	if !found || !strings.Contains(section, `state "代管中" as s_Managed`) ||
		!strings.Contains(section, `state "已結束代管" as s_Ended`) ||
		!strings.Contains(section, "s_Managed --> s_Ended") || !strings.Contains(section, "s_Ended --> s_Managed") {
		t.Errorf("missing property state names or transitions in:\n%s", section)
	}
}
