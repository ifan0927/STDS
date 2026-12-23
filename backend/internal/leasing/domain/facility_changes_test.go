package domain

import (
	"reflect"
	"testing"
)

func TestLEASE_002_FacilityTransitions(t *testing.T) {
	want := map[Status][]Status{Active: {Inactive}, Inactive: {Active}}
	if !reflect.DeepEqual(facilityTransitions, want) {
		t.Errorf("facility transitions = %v, want %v", facilityTransitions, want)
	}
}
