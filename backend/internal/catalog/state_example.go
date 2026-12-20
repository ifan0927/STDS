package catalog

type ExampleState string

const (
	Ready ExampleState = "ready"
	Done  ExampleState = "done"
)

var ExampleTransitions = map[ExampleState][]ExampleState{
	Ready: {Done},
	Done:  {},
}

func ParseExampleState(raw string) (ExampleState, bool) {
	switch ExampleState(raw) {
	case Ready:
		return Ready, true
	case Done:
		return Done, true
	}
	return "", false
}
