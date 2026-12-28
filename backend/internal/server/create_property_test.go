package server_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"stds/backend/internal/apigen"
	leasing "stds/backend/internal/leasing/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/server"
)

func (sampleProperties) CreateProperty(context.Context, string, string, string) (string, error) {
	return pendingID, nil
}

func createProperty(actor, key, name, address, landlordID string) contractRequest {
	body, _ := json.Marshal(map[string]string{"name": name, "address": address, "landlordId": landlordID})
	return contractRequest{method: "POST", path: "/properties", actor: actor, idempotencyKey: key, body: string(body)}
}

func TestCreatePropertyPermissionAndMe(t *testing.T) {
	const action = "leasing.property.create"
	if usecase.Matrix()[action].Audit != usecase.Audited {
		t.Errorf("%s must be audited", action)
	}
	s := newContractServer(t)
	for _, tc := range []struct {
		actor string
		want  bool
	}{
		{asAdmin, true},
		{asStaff, true},
		{activeID + ":scrivener_staff", false},
		{pendingID + ":", false},
	} {
		_, rec := s.send(contractRequest{method: "GET", path: "/me", actor: tc.actor})
		var me apigen.Me
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &me) != nil || slices.Contains(me.AllowedActions, action) != tc.want {
			t.Errorf("/me as %s = %d %s, want %s present = %t", tc.actor, rec.Code, rec.Body, action, tc.want)
		}
	}
}

func TestCreatePropertyValidationBeforeLookups(t *testing.T) {
	// Any call to either nil embedded store fails the test, even a read
	// whose result would be discarded when reporting validation errors.
	h, err := server.New(server.Config{
		Logger: slog.New(slog.DiscardHandler), Authenticate: authenticateFromHeader,
		Deps:  usecase.NewDeps(passTx{}, nopAudit{}, newMemKeys(), time.Now),
		Users: newMemUsers(), Facilities: sampleFacilities{},
		Parties: struct{ leasing.PartyStore }{}, Properties: struct{ leasing.PropertyStore }{},
		Rooms:  sampleRooms{},
		Leases: sampleLeases{},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := contractServer{handler: h}
	c := loadContract(t)
	for i, tc := range []struct {
		test, name, address string
		want                map[string]string
	}{
		{"LEASE-008 blank name", " 　 ", "一號", map[string]string{"name": "leasing.property_name_required"}},
		{"LEASE-010 blank address", "河岸", " 　 ", map[string]string{"address": "leasing.property_address_required"}},
		{"LEASE-008 both invalid", "河\x00岸", "一\x00號", map[string]string{
			"name": "leasing.property_name_invalid", "address": "leasing.property_address_invalid",
		}},
		{"LEASE-010 both over the limit", strings.Repeat("名", 51), strings.Repeat("址", 101), map[string]string{
			"name": "platform.invalid_request", "address": "platform.invalid_request",
		}},
	} {
		t.Run(tc.test, func(t *testing.T) {
			req, rec := s.send(createProperty(asStaff, "invalid"+strconv.Itoa(i), tc.name, tc.address, unknownID))
			if rec.Code != 422 {
				t.Fatalf("got %d %s, want 422", rec.Code, rec.Body)
			}
			c.validate(t, req, rec)
			p := decodeProblem(t, rec)
			if p.Errors == nil || len(*p.Errors) != len(tc.want) {
				t.Fatalf("got %s, want errors %v", rec.Body, tc.want)
			}
			for field, code := range tc.want {
				if !slices.ContainsFunc(*p.Errors, func(e apigen.FieldError) bool { return e.Field == field && e.Code == code }) {
					t.Errorf("got %s, want %s on %s", rec.Body, code, field)
				}
			}
		})
	}
}
