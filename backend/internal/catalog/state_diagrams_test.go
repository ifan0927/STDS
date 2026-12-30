package catalog_test

import (
	"cmp"
	"go/constant"
	"go/types"
	"slices"
	"strings"
	"testing"

	"stds/backend/internal/leasing/domain"
)

var facilityStatusNames = map[domain.Status]string{
	domain.Active:   "使用中",
	domain.Inactive: "已停用",
}

var propertyStatusNames = map[domain.PropertyStatus]string{
	domain.Managed: "代管中",
	domain.Ended:   "已結束代管",
}

var roomStatusNames = map[domain.RoomStatus]string{
	domain.Rentable:     "啟用中",
	domain.RoomInactive: "已停用",
}

// diagram is one transition table, ready to draw.
type diagram struct {
	pkg, table string
	states     []string // in declaration order
	labels     map[string]string
	moves      map[string][]string
}

// diagrams returns the transition tables stateMachines finds in p. It
// leaves malformed tables to TestRepositoryStateMachines.
func diagrams(p *checkedPackage) []diagram {
	var out []diagram
	tables, _ := stateMachines(p)
	scope := p.pkg.Scope()
	for name, moves := range tables {
		state := scope.Lookup(name).Type().Underlying().(*types.Map).Key()
		var states []string
		for _, s := range scope.Names() {
			if k, ok := scope.Lookup(s).(*types.Const); ok && types.Identical(k.Type(), state) {
				states = append(states, s)
			}
		}
		slices.SortFunc(states, func(a, b string) int { return cmp.Compare(scope.Lookup(a).Pos(), scope.Lookup(b).Pos()) })
		d := diagram{pkg: strings.TrimPrefix(p.path, modulePath+"/"), table: name, states: states, moves: moves}
		if d.pkg == "internal/leasing/domain" {
			switch name {
			case "facilityTransitions":
				d.labels = stateLabels(scope, states, facilityStatusNames)
			case "propertyTransitions":
				d.labels = stateLabels(scope, states, propertyStatusNames)
			case "roomTransitions":
				d.labels = stateLabels(scope, states, roomStatusNames)
			}
		}
		out = append(out, d)
	}
	return out
}

func stateLabels[S ~string](scope *types.Scope, states []string, names map[S]string) map[string]string {
	labels := make(map[string]string, len(states))
	for _, s := range states {
		value := scope.Lookup(s).(*types.Const).Val()
		labels[s] = names[S(constant.StringVal(value))]
	}
	return labels
}

// drawDiagrams renders one section per table. The "s_" prefix keeps state
// names apart from Mermaid's keywords, which ignore case (End, Note, State).
func drawDiagrams(all []diagram) string {
	if len(all) == 0 {
		return "目前沒有任何狀態機。\n"
	}
	slices.SortFunc(all, func(a, b diagram) int {
		return cmp.Or(cmp.Compare(a.pkg, b.pkg), cmp.Compare(a.table, b.table))
	})
	var b strings.Builder
	b.WriteString("有中文對照表的轉換表顯示中文狀態名稱，其餘節點顯示 Go 常數名稱。轉換表沒有宣告起始狀態，因此圖上不標起點；指向終點的狀態不能再轉換。\n")
	for _, d := range all {
		b.WriteString("\n## " + d.pkg + "." + d.table + "\n\n```mermaid\nstateDiagram-v2\n")
		for _, s := range d.states {
			b.WriteString("    state \"" + cmp.Or(d.labels[s], s) + "\" as s_" + s + "\n")
		}
		for _, from := range d.states {
			for _, to := range d.moves[from] {
				b.WriteString("    s_" + from + " --> s_" + to + "\n")
			}
			if len(d.moves[from]) == 0 {
				b.WriteString("    s_" + from + " --> [*]\n")
			}
		}
		b.WriteString("```\n")
	}
	return b.String()
}

func stateDiagramsBody() string {
	prog, err := loadProgram()
	if err != nil {
		panic(err)
	}
	var all []diagram
	for _, mp := range prog.packages {
		p, err := prog.checkDir(mp)
		if err != nil {
			panic(err)
		}
		all = append(all, diagrams(p)...)
	}
	return drawDiagrams(all)
}

func TestStateDiagrams(t *testing.T) {
	var all []diagram
	for _, s := range []struct{ path, src string }{
		{modulePath + "/internal/platform/domain", `package domain
type Light int
const (On Light = iota; Off)
var Toggle = map[Light][]Light{Off: {On}, On: {Off}}
type Phase string
const (State Phase = "state"; Note Phase = "note"; End Phase = "end"; Alone Phase = "alone")
var Moves = map[Phase][]Phase{End: {}, Alone: {}, Note: {State, End}, State: {Note}}`},
		{modulePath + "/internal/billing/domain", `package domain
type Step string
const Only Step = "only"
var Zero = map[Step][]Step{Only: {}}`},
	} {
		p, err := load(t).checkSource(s.path, s.src)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, diagrams(p)...)
	}
	_, got, _ := strings.Cut(drawDiagrams(all), "\n\n")
	// "~~~" stands for the code fence, which a raw string cannot hold.
	want := strings.ReplaceAll(`## internal/billing/domain.Zero

~~~mermaid
stateDiagram-v2
    state "Only" as s_Only
    s_Only --> [*]
~~~

## internal/platform/domain.Moves

~~~mermaid
stateDiagram-v2
    state "State" as s_State
    state "Note" as s_Note
    state "End" as s_End
    state "Alone" as s_Alone
    s_State --> s_Note
    s_Note --> s_State
    s_Note --> s_End
    s_End --> [*]
    s_Alone --> [*]
~~~

## internal/platform/domain.Toggle

~~~mermaid
stateDiagram-v2
    state "On" as s_On
    state "Off" as s_Off
    s_On --> s_Off
    s_Off --> s_On
~~~
`, "~~~", "```")
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if got := drawDiagrams(nil); got != "目前沒有任何狀態機。\n" {
		t.Errorf("without state machines: got %q", got)
	}
}
