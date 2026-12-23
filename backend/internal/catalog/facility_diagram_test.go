package catalog_test

import (
	"strings"
	"testing"

	"stds/backend/internal/leasing/domain"
)

func TestLEASE_002_FacilityStateNames(t *testing.T) {
	// Keep the expected labels exhaustive as well as checking the generator's map.
	want := map[domain.Status]string{domain.Active: "使用中", domain.Inactive: "已停用"}
	for status, label := range want {
		if got := facilityStatusNames[status]; got != label {
			t.Errorf("label for %s = %q, want %q", status, got, label)
		}
	}
	body := stateDiagramsBody()
	_, section, found := strings.Cut(body, "## internal/leasing/domain.facilityTransitions\n")
	section, _, _ = strings.Cut(section, "```\n")
	if !found || !strings.Contains(section, `state "使用中" as s_Active`) ||
		!strings.Contains(section, `state "已停用" as s_Inactive`) ||
		!strings.Contains(section, "s_Active --> s_Inactive") || !strings.Contains(section, "s_Inactive --> s_Active") {
		t.Errorf("missing facility states or transitions in:\n%s", body)
	}
}
