package api_test

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"stds/backend/internal/apigen"
)

func optionalRoomField(t *testing.T, field string) *openapi3.Schema {
	t.Helper()
	spec, err := apigen.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	body := spec.Paths.Value("/rooms").Post.RequestBody.Value.Content["application/json"].Schema.Value
	if body.Properties[field] == nil || slices.Contains(body.Required, field) {
		t.Fatalf("POST /rooms must accept %s as an optional field", field)
	}
	return body.Properties[field].Value
}

func TestLEASE_019_NewRoomFloorContract(t *testing.T) {
	floor := optionalRoomField(t, "floor")
	longest := strings.Repeat("𠮷", 10)
	if !floor.Type.Is("string") || floor.VisitJSON("") != nil || floor.VisitJSON(" 　"+longest+"　 ") != nil ||
		floor.VisitJSON(" 　"+longest+"甲　 ") == nil {
		t.Error("floor must allow empty strings and at most 10 characters after trimming spaces")
	}
}

func TestLEASE_019_NewRoomAreaContract(t *testing.T) {
	area := optionalRoomField(t, "areaHundredths")
	if !area.Type.Is("integer") || area.Max == nil || *area.Max != math.MaxInt32 {
		t.Error("areaHundredths must declare an integer maximum of 2147483647")
	}
	for value, valid := range map[float64]bool{
		-1: false, 0: false, 1: true, 1.5: false, math.MaxInt32: true, math.MaxInt32 + 1: false,
	} {
		if err := area.VisitJSON(value); (err == nil) != valid {
			t.Errorf("areaHundredths %v: %v, want valid = %t", value, err, valid)
		}
	}
}

func TestLEASE_022_NewRoomNoteContract(t *testing.T) {
	note := optionalRoomField(t, "note")
	if !note.Type.Is("string") || note.MaxLength == nil || *note.MaxLength != 4000 ||
		note.VisitJSON("") != nil || note.VisitJSON(strings.Repeat("🏠", 2000)) != nil ||
		note.VisitJSON(strings.Repeat("字", 4000)) != nil || note.VisitJSON(strings.Repeat("字", 4001)) == nil {
		t.Error("note must allow empty strings and up to 4000 units at the contract boundary")
	}
}
