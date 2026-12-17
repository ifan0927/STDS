package catalog_test

import (
	"regexp"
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
		if !codeID.MatchString(c.ID) {
			t.Errorf("code %q: id must be <module>.<snake_case>", c.ID)
		}
		if seen[c.ID] {
			t.Errorf("code %q defined twice", c.ID)
		}
		seen[c.ID] = true
		if c.Kind < domain.KindInvalid || c.Kind > domain.KindInternal {
			t.Errorf("code %q: unknown kind %d", c.ID, c.Kind)
		}
		if c.Message == "" {
			t.Errorf("code %q: message is empty", c.ID)
		}
	}
}
