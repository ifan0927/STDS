package server_test

import "testing"

func TestLEASE_004_ExtraPropertyAndBlankPartyName(t *testing.T) {
	s := newContractServer(t)
	c := loadContract(t)
	for _, body := range []string{
		`{"category":"person","name":" 　","phones":[],"x":1}`,
		`{"category":"person","name":" 　","phones":[],"x":1,"y":2}`,
	} {
		req, rec := s.send(createParty(asStaff, "extra-property", body))
		c.validate(t, req, rec)
		p := decodeProblem(t, rec)
		if rec.Code != 422 || p.Code != "platform.invalid_request" {
			t.Errorf("%s: want 422 with a request-level error, got %d %s", body, rec.Code, rec.Body)
		}
		if p.Errors == nil || len(*p.Errors) != 1 || (*p.Errors)[0].Field != "name" || (*p.Errors)[0].Code != "leasing.party_name_required" {
			t.Errorf("%s: want the missing name error alongside the request error, got %s", body, rec.Body)
		}
	}
}
