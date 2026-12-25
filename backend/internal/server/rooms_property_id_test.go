package server_test

import (
	"net/url"
	"slices"
	"testing"

	"stds/backend/internal/apigen"
)

// The UUID parser behind format: uuid also accepts other spellings, so
// propertyId must still be rejected unless it is a canonical UUID.
func TestRoomListRejectsNonCanonicalPropertyID(t *testing.T) {
	s := newContractServer(t)
	c := loadContract(t)
	for _, value := range []string{
		"x" + pendingID + "x",
		"00000000000040008000000000000002",
		"{" + pendingID + "}",
		"urn:uuid:" + pendingID,
	} {
		t.Run(value, func(t *testing.T) {
			req, rec := s.send(contractRequest{method: "GET", path: "/rooms?propertyId=" + url.QueryEscape(value), actor: asStaff})
			c.validate(t, req, rec)
			if rec.Code != 422 {
				t.Fatalf("got %d %s, want 422", rec.Code, rec.Body)
			}
			p := decodeProblem(t, rec)
			if p.Code != "platform.invalid_request" || p.Errors == nil ||
				!slices.ContainsFunc(*p.Errors, func(e apigen.FieldError) bool { return e.Field == "propertyId" }) {
				t.Errorf("got %s, want platform.invalid_request at propertyId", rec.Body)
			}
		})
	}
}
