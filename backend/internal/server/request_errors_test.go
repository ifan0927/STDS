package server_test

import (
	"slices"
	"strings"
	"testing"
)

func TestContractRequestErrors(t *testing.T) {
	s := newContractServer(t)
	c := loadContract(t)
	for _, tc := range []struct {
		req  contractRequest
		want []string
	}{
		{createFacility(asStaff, "k", `{"category":"other","name":""}`), []string{"category", "name"}},
		// The key violates both the length and pattern constraints.
		{createFacility(asStaff, strings.Repeat("a", 200)+" b", `{"category":"room"}`), []string{"Idempotency-Key", "name"}},
		{createFacility(asStaff, "k", `{"category":"room","name":"床","extra":1}`), nil},
		{contractRequest{method: "GET", path: "/users?page=0&pageSize=101", actor: asAdmin}, []string{"page", "pageSize"}},
	} {
		req, rec := s.send(tc.req)
		c.validate(t, req, rec)
		p := decodeProblem(t, rec)
		var fields []string
		if p.Errors != nil {
			for _, e := range *p.Errors {
				fields = append(fields, e.Field)
			}
		}
		slices.Sort(fields)
		if rec.Code != 422 || p.Code != "platform.invalid_request" || !slices.Equal(fields, tc.want) {
			t.Errorf("%s: got %d %s, want 422 with fields %v", tc.req.path, rec.Code, rec.Body, tc.want)
		}
	}
}
