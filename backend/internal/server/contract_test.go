package server_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"

	"stds/backend/internal/apigen"
	leasing "stds/backend/internal/leasing/application"
	"stds/backend/internal/leasing/domain"
	platformapp "stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/infrastructure/identitynumber"
	"stds/backend/internal/platform/infrastructure/secretbox"
	"stds/backend/internal/server"
)

// The contract tests send requests to the whole server and validate every
// response (status, headers, body) against api/openapi.yaml. Every
// operation in the contract must be exercised with at least one success
// and one error.

// contractFile is the contract itself, not the copy embedded in apigen, so
// a response the source contract does not describe fails even before
// `make generate` runs.
const contractFile = "../../../api/openapi.yaml"

// LEASE-001 samples for POST /facilities.
const (
	facilityName           = "床"
	facilityMaxLength      = 20
	facilitySpace          = " "
	facilityFullWidthSpace = "\u3000"
	facilityKey            = "k"
	facilityWifiBody       = `{"category":"room","name":"Wifi"}`
)

// The people every contract test starts with.
const (
	adminID    = "00000000-0000-4000-8000-000000000001"
	pendingID  = "00000000-0000-4000-8000-000000000002"
	activeID   = "00000000-0000-4000-8000-000000000003"
	inactiveID = "00000000-0000-4000-8000-000000000004"
	unknownID  = "00000000-0000-4000-8000-0000000000ff"
)

func contractPeople() []platformapp.UserRecord {
	created := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	return []platformapp.UserRecord{
		{ID: adminID, Email: "admin@estate.tw", DisplayName: "管理員", Active: true, LoggedIn: true, Roles: []usecase.Role{usecase.RoleAdmin}, CreatedAt: created},
		{ID: pendingID, Email: "pending@estate.tw", DisplayName: "新人", Active: true, CreatedAt: created},
		{ID: activeID, Email: "active@estate.tw", DisplayName: "員工", Active: true, LoggedIn: true, Roles: []usecase.Role{usecase.RoleLeasingStaff}, CreatedAt: created},
		{ID: inactiveID, Email: "inactive@estate.tw", DisplayName: "離職", LoggedIn: true, CreatedAt: created},
	}
}

// Actors, in the form of testActorHeader.
const (
	asAdmin = adminID + ":admin"
	asStaff = activeID + ":leasing_staff"
	asNone  = "" // not logged in
)

type contractRequest struct {
	method, path, actor string
	idempotencyKey      string // sent as Idempotency-Key when not empty
	body                string // JSON, sent when not empty
}

type contractCase struct {
	name string
	req  contractRequest
	// status is the expected status; code the Problem code of an error,
	// and field, when set, a field that one of its field errors names.
	status      int
	code, field string
	// sendTwice sends the request again and expects the same response.
	sendTwice bool
	// check, when set, checks the decoded body of a successful response.
	check func(t *testing.T, body []byte)
}

func createFacility(actor, key, body string) contractRequest {
	return contractRequest{method: "POST", path: "/facilities", actor: actor, idempotencyKey: key, body: body}
}

func changeFacility(id, verb, body string) contractRequest {
	return contractRequest{method: "POST", path: "/facilities/" + id + "/" + verb, actor: asStaff, body: body}
}

func renameFacility(id, name string) contractRequest {
	value, _ := json.Marshal(name)
	return changeFacility(id, "rename", `{"name":`+string(value)+`}`)
}

func contractCases(t *testing.T) []contractCase {
	token := sampleRentToken(t)
	saveRent := adjustRent(asStaff, activeID, pendingID, 6000, token)
	withoutKey := saveRent
	withoutKey.idempotencyKey = ""
	renewToken := sampleRenewalToken(t)
	renew := renewLease(asStaff, activeID, "2026-12-31", 6000, renewToken)
	renewWithoutKey := renew
	renewWithoutKey.idempotencyKey = ""
	user := "/users/"
	newUser := `{"email":"new@estate.tw","displayName":"新同事"}`
	room := func(name string) contractRequest {
		return createFacility(asStaff, facilityKey, fmt.Sprintf(`{"category":"room","name":"%s"}`, name))
	}
	withReceipt := func(receipt map[string]string) contractRequest {
		return monthlyLease(activeID).requestWithDeposit(asStaff, "lease", map[string]any{"amount": 9300, "receipt": receipt})
	}
	terms := monthlyLease(activeID)
	withTenant := func(actor string, tenant map[string]any) contractRequest {
		return newTenantRequest(terms, actor, "tenant", tenant)
	}
	tenant := passportTenant("TENANT42")
	noPhone := passportTenant("TENANT42")
	noPhone["phones"] = []string{}
	noIdentity := passportTenant("TENANT42")
	delete(noIdentity, "identityType")
	delete(noIdentity, "identityNumber")
	typeOnly := passportTenant("TENANT42")
	delete(typeOnly, "identityNumber")
	numberOnly := passportTenant("TENANT42")
	delete(numberOnly, "identityType")
	invalid := func(field string) apigen.FieldError {
		return apigen.FieldError{Field: field, Code: "platform.invalid_request", Message: "請求內容格式不正確"}
	}
	phoneRequired := apigen.FieldError{Field: "newTenant.phones", Code: "leasing.new_tenant_phone_required", Message: "請填寫電話"}
	numberRequired := apigen.FieldError{Field: "newTenant.identityNumber", Code: "leasing.party_identity_required", Message: "請填寫證號"}
	badRent, badDates := terms, terms
	badRent.MonthlyRent = 0
	badPhone := passportTenant("TENANT42")
	badPhone["phones"] = []string{"ABC"}
	badDates.EndDate = "2025-12-31"
	badParty := passportTenant("BAD-123")
	badParty["name"], badParty["birthDate"] = "　 ", "2999-01-01"
	longestName := strings.Repeat("名", 100)
	return []contractCase{
		// getMe
		{name: "getMe", req: contractRequest{method: "GET", path: "/me", actor: asStaff}, status: 200},
		{name: "getMe not logged in", req: contractRequest{method: "GET", path: "/me", actor: asNone}, status: 401, code: "platform.unauthenticated"},

		// listProperties
		{name: "properties admin", req: contractRequest{method: "GET", path: "/properties", actor: asAdmin}, status: 200},
		{name: "properties leasing", req: contractRequest{method: "GET", path: "/properties", actor: asStaff}, status: 200},
		{name: "properties scrivener", req: contractRequest{method: "GET", path: "/properties", actor: activeID + ":scrivener_staff"}, status: 403, code: "platform.forbidden"},
		{name: "properties no role", req: contractRequest{method: "GET", path: "/properties", actor: pendingID + ":"}, status: 403, code: "platform.forbidden"},
		{name: "properties page", req: contractRequest{method: "GET", path: "/properties?page=0", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "page"},
		{name: "properties large page", req: contractRequest{method: "GET", path: "/properties?page=100001", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "page"},
		{name: "properties malformed page", req: contractRequest{method: "GET", path: "/properties?page=abc", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "page"},
		{name: "properties page size", req: contractRequest{method: "GET", path: "/properties?pageSize=101", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "pageSize"},
		{name: "properties zero page size", req: contractRequest{method: "GET", path: "/properties?pageSize=0", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "pageSize"},
		{name: "properties sort", req: contractRequest{method: "GET", path: "/properties?sort=address", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "sort"},
		{name: "properties status", req: contractRequest{method: "GET", path: "/properties?status=active", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "status"},
		{name: "properties empty status", req: contractRequest{method: "GET", path: "/properties?status=", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "status"},
		{name: "properties repeated status", req: contractRequest{method: "GET", path: "/properties?status=managed&status=ended", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "status"},

		// createProperty
		{name: "create property leasing", req: createProperty(asStaff, "k", "河岸", "一號", adminID), status: 201, sendTwice: true},
		{name: "create property admin", req: createProperty(asAdmin, "k", "河岸", "一號", adminID), status: 201},
		{name: "create property scrivener", req: createProperty(activeID+":scrivener_staff", "k", "河岸", "一號", adminID), status: 403, code: "platform.forbidden"},
		{name: "create property no role", req: createProperty(pendingID+":", "k", "河岸", "一號", adminID), status: 403, code: "platform.forbidden"},
		{name: "property missing key", req: createProperty(asStaff, "", "河岸", "一號", adminID), status: 422, code: "platform.invalid_request", field: "Idempotency-Key"},
		{name: "property invalid key", req: createProperty(asStaff, "a b", "河岸", "一號", adminID), status: 422, code: "platform.invalid_request", field: "Idempotency-Key"},
		{name: "property malformed landlord", req: createProperty(asStaff, "k", "河岸", "一號", "bad-id"), status: 422, code: "platform.invalid_request", field: "landlordId"},
		{name: "LEASE-008 property missing name", req: contractRequest{method: "POST", path: "/properties", actor: asStaff, idempotencyKey: "k", body: `{"address":"一號","landlordId":"` + adminID + `"}`}, status: 422, code: "platform.invalid_request", field: "name"},
		{name: "LEASE-010 property missing address", req: contractRequest{method: "POST", path: "/properties", actor: asStaff, idempotencyKey: "k", body: `{"name":"河岸","landlordId":"` + adminID + `"}`}, status: 422, code: "platform.invalid_request", field: "address"},
		{name: "property missing landlord", req: contractRequest{method: "POST", path: "/properties", actor: asStaff, idempotencyKey: "k", body: `{"name":"河岸","address":"一號"}`}, status: 422, code: "platform.invalid_request", field: "landlordId"},

		// getProperty
		{name: "view property leasing", req: viewProperty(asStaff, activeID), status: 200},
		{name: "view property admin", req: viewProperty(asAdmin, activeID), status: 200},
		{name: "view property scrivener", req: viewProperty(activeID+":scrivener_staff", activeID), status: 403, code: "platform.forbidden"},
		{name: "view property no role", req: viewProperty(pendingID+":", activeID), status: 403, code: "platform.forbidden"},
		{name: "view property malformed ID", req: viewProperty(asStaff, "bad"), status: 422, code: "platform.invalid_request", field: "id"},

		// updateProperty
		{name: "update property leasing", req: updateProperty(asStaff, activeID, "河岸", "一號", adminID), status: 200},
		{name: "update property admin", req: updateProperty(asAdmin, activeID, "河岸", "一號", adminID), status: 200},
		{name: "update property scrivener", req: updateProperty(activeID+":scrivener_staff", activeID, "河岸", "一號", adminID), status: 403, code: "platform.forbidden"},
		{name: "update property no role", req: updateProperty(pendingID+":", activeID, "河岸", "一號", adminID), status: 403, code: "platform.forbidden"},
		{name: "update property malformed ID", req: updateProperty(asStaff, "bad", "河岸", "一號", adminID), status: 422, code: "platform.invalid_request", field: "id"},
		{name: "update property rejects status", req: contractRequest{method: "PUT", path: "/properties/" + activeID, actor: asStaff,
			body: `{"name":"河岸","address":"一號","landlordId":"` + adminID + `","status":"ended"}`}, status: 422, code: "platform.invalid_request"},

		// endProperty and restoreProperty
		{name: "LEASE-013 end managed property", req: propertyCommand(asStaff, activeID, "end"), status: 200},
		{name: "LEASE-013 end ended property", req: propertyCommand(asStaff, inactiveID, "end"), status: 409, code: "leasing.property_state"},
		{name: "LEASE-013 restore ended property", req: propertyCommand(asAdmin, inactiveID, "restore"), status: 200},
		{name: "LEASE-013 restore managed property", req: propertyCommand(asAdmin, activeID, "restore"), status: 409, code: "leasing.property_state"},

		// deleteProperty
		{name: "LEASE-015 delete property admin", req: deleteProperty(asAdmin, activeID), status: 204, check: wantEmptyDelete},
		{name: "LEASE-015 delete property leasing", req: deleteProperty(asStaff, activeID), status: 403, code: "platform.forbidden"},
		{name: "LEASE-015 delete property scrivener", req: deleteProperty(activeID+":scrivener_staff", activeID), status: 403, code: "platform.forbidden"},
		{name: "LEASE-015 delete property no role", req: deleteProperty(pendingID+":", activeID), status: 403, code: "platform.forbidden"},

		// listWorkbenchRows
		{name: "LEASE-046 workbench due", req: contractRequest{method: "GET", path: "/workbench-rows?view=due", actor: asStaff}, status: 200},
		{name: "LEASE-046 workbench due forbidden", req: contractRequest{method: "GET", path: "/workbench-rows?view=due", actor: activeID + ":scrivener_staff"}, status: 403, code: "platform.forbidden"},
		{name: "LEASE-037 workbench long query", req: contractRequest{method: "GET", path: "/workbench-rows?q=" + longestName + "甲", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "q"},
		{name: "LEASE-037 workbench control character", req: contractRequest{method: "GET", path: "/workbench-rows?q=a%00b", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "q"},
		{name: "LEASE-038 workbench staff", req: contractRequest{method: "GET", path: "/workbench-rows", actor: asStaff}, status: 200},
		{name: "LEASE-038 workbench scrivener", req: contractRequest{method: "GET", path: "/workbench-rows", actor: activeID + ":scrivener_staff"}, status: 403, code: "platform.forbidden"},
		// listRooms
		{name: "rooms admin", req: contractRequest{method: "GET", path: "/rooms", actor: asAdmin}, status: 200},
		{name: "rooms leasing", req: contractRequest{method: "GET", path: "/rooms?propertyId=" + activeID, actor: asStaff}, status: 200},
		{name: "rooms scrivener", req: contractRequest{method: "GET", path: "/rooms", actor: activeID + ":scrivener_staff"}, status: 403, code: "platform.forbidden"},
		{name: "rooms no role", req: contractRequest{method: "GET", path: "/rooms", actor: pendingID + ":"}, status: 403, code: "platform.forbidden"},
		{name: "rooms page", req: contractRequest{method: "GET", path: "/rooms?page=0", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "page"},
		{name: "rooms large page", req: contractRequest{method: "GET", path: "/rooms?page=100001", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "page"},
		{name: "rooms malformed page", req: contractRequest{method: "GET", path: "/rooms?page=abc", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "page"},
		{name: "rooms page size", req: contractRequest{method: "GET", path: "/rooms?pageSize=101", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "pageSize"},
		{name: "rooms zero page size", req: contractRequest{method: "GET", path: "/rooms?pageSize=0", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "pageSize"},
		{name: "rooms malformed propertyId", req: contractRequest{method: "GET", path: "/rooms?propertyId=bad", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "propertyId"},
		{name: "rooms empty propertyId", req: contractRequest{method: "GET", path: "/rooms?propertyId=", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "propertyId"},
		{name: "rooms query with propertyId", req: contractRequest{method: "GET", path: "/rooms?q=A%25_%5C&propertyId=" + activeID, actor: asStaff}, status: 200},
		{name: "rooms longest query", req: contractRequest{method: "GET", path: "/rooms?q=" + longestName, actor: asStaff}, status: 200},
		{name: "rooms long query", req: contractRequest{method: "GET", path: "/rooms?q=" + longestName + "甲", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "q"},
		{name: "rooms NUL", req: contractRequest{method: "GET", path: "/rooms?q=%00", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "q"},

		// createRoom
		{name: "LEASE-051 create room without meter", req: roomWithDetails(t, pendingID, "101", map[string]any{"hasMeter": false}), status: 201, check: wantRoomWithoutMeter},
		{name: "LEASE-051 create room missing hasMeter", req: contractRequest{method: "POST", path: "/rooms", actor: asStaff, idempotencyKey: "k",
			body: `{"propertyId":"` + pendingID + `","number":"101","type":"suite","rents":` + oneRoomRent + `}`},
			status: 422, code: "platform.invalid_request", field: "hasMeter"},
		{name: "LEASE-017 create room leasing", req: createRoom(asStaff, "k", pendingID, "101", "suite"), status: 201, sendTwice: true},
		{name: "LEASE-017 create room admin", req: createRoom(asAdmin, "k", pendingID, "101", "suite"), status: 201},
		{name: "LEASE-017 create room scrivener", req: createRoom(activeID+":scrivener_staff", "k", pendingID, "101", "suite"), status: 403, code: "platform.forbidden"},
		{name: "LEASE-017 create room no role", req: createRoom(pendingID+":", "k", pendingID, "101", "suite"), status: 403, code: "platform.forbidden"},
		{name: "LEASE-017 room missing key", req: createRoom(asStaff, "", pendingID, "101", "suite"), status: 422, code: "platform.invalid_request", field: "Idempotency-Key"},
		{name: "LEASE-017 room invalid key", req: createRoom(asStaff, "a b", pendingID, "101", "suite"), status: 422, code: "platform.invalid_request", field: "Idempotency-Key"},
		{name: "LEASE-014 room missing property", req: contractRequest{method: "POST", path: "/rooms", actor: asStaff, idempotencyKey: "k", body: `{"number":"101","type":"suite","hasMeter":true,"rents":` + oneRoomRent + `}`}, status: 422, code: "platform.invalid_request", field: "propertyId"},
		{name: "LEASE-017 room missing number", req: contractRequest{method: "POST", path: "/rooms", actor: asStaff, idempotencyKey: "k", body: `{"propertyId":"` + pendingID + `","type":"suite","hasMeter":true,"rents":` + oneRoomRent + `}`}, status: 422, code: "platform.invalid_request", field: "number"},
		{name: "LEASE-018 room missing type", req: contractRequest{method: "POST", path: "/rooms", actor: asStaff, idempotencyKey: "k", body: `{"propertyId":"` + pendingID + `","number":"101","hasMeter":true,"rents":` + oneRoomRent + `}`}, status: 422, code: "platform.invalid_request", field: "type"},
		{name: "LEASE-014 room malformed property", req: createRoom(asStaff, "k", "bad-id", "101", "suite"), status: 422, code: "platform.invalid_request", field: "propertyId"},
		{name: "LEASE-014 room noncanonical property", req: createRoom(asStaff, "k", "{"+pendingID+"}", "101", "suite"), status: 422, code: "platform.invalid_request", field: "propertyId"},
		{name: "LEASE-017 room long number", req: createRoom(asStaff, "k", pendingID, " 　"+strings.Repeat("房", 21)+"　 ", "suite"), status: 422, code: "platform.invalid_request", field: "number"},
		{name: "LEASE-018 room invalid type", req: createRoom(asStaff, "k", pendingID, "101", "studio"), status: 422, code: "platform.invalid_request", field: "type"},

		// updateRoom
		{name: "LEASE-051 update room without meter", req: roomUpdateWith(t, updateRoom(asStaff, activeID, "101"), map[string]any{"hasMeter": false}), status: 200, check: wantRoomWithoutMeter},
		{name: "LEASE-051 update room missing hasMeter", req: contractRequest{method: "PUT", path: "/rooms/" + activeID, actor: asStaff,
			body: `{"number":"101","type":"suite","rents":` + oneRoomRent + `}`},
			status: 422, code: "platform.invalid_request", field: "hasMeter"},
		{name: "LEASE-016 update room leasing", req: updateRoom(asStaff, activeID, "101"), status: 200},
		{name: "LEASE-016 update room admin", req: updateRoom(asAdmin, activeID, "101"), status: 200},
		{name: "LEASE-016 update room scrivener", req: updateRoom(activeID+":scrivener_staff", activeID, "101"), status: 403, code: "platform.forbidden"},
		{name: "LEASE-016 update room no role", req: updateRoom(pendingID+":", activeID, "101"), status: 403, code: "platform.forbidden"},

		// getRoom
		{name: "LEASE-051 view room without meter", req: viewRoom(asStaff, activeID), status: 200, check: wantRoomWithoutMeter},
		{name: "LEASE-051 view room meter forbidden", req: viewRoom(pendingID+":", leasedRoomID), status: 403, code: "platform.forbidden"},
		{name: "view room leasing", req: viewRoom(asStaff, activeID), status: 200},
		{name: "view room admin", req: viewRoom(asAdmin, activeID), status: 200},
		{name: "view room scrivener", req: viewRoom(activeID+":scrivener_staff", activeID), status: 403, code: "platform.forbidden"},
		{name: "view room no role", req: viewRoom(pendingID+":", activeID), status: 403, code: "platform.forbidden"},
		{name: "view room malformed ID", req: viewRoom(asStaff, "bad"), status: 422, code: "platform.invalid_request", field: "id"},

		// createReceipts
		{name: "LEASE-040 confirmed settlement", req: receiptRequest(activeID, "confirm", "cash", "2025-12-31", true, receiptItem{pendingID, 5000, true}),
			status: 201},
		{name: "LEASE-045 possible duplicate", req: createReceipts(activeID, "warn", "cash", "2025-12-31", receiptItem{pendingID, 5000, true}),
			status: 409, code: "leasing.receipt_possible_duplicate", field: "items[0].amount"},
		{name: "LEASE-044 create receipts", req: createReceipts(activeID, "collect", "cash", "2025-12-31", receiptItem{pendingID, 3000, false}), status: 201},
		{name: "LEASE-044 missing charge", req: createReceipts(activeID, "missing", "cash", "2025-12-31", receiptItem{unknownID, 1, false}),
			status: 422, code: "leasing.receipt_charge_unknown", field: "items[0].chargeId"},

		// adjustCharge
		{name: "LEASE-042 adjust charge", req: adjustCharge(asStaff, activeID, pendingID, 5500), status: 200},
		{name: "LEASE-042 missing charge", req: adjustCharge(asAdmin, activeID, unknownID, 5500),
			status: 404, code: "leasing.charge_not_found"},

		// Rent adjustment and renewal previews
		{name: "LEASE-047 adjust rent preview", req: adjustmentPreview(asStaff, activeID, pendingID, 6000), status: 200},
		{name: "LEASE-047 adjust missing lease", req: adjustmentPreview(asAdmin, unknownID, pendingID, 6000),
			status: 404, code: "leasing.lease_not_found"},
		{name: "LEASE-048 renewal preview", req: renewalPreview(asAdmin, activeID, "2026-12-31", 6000), status: 200},
		{name: "LEASE-048 renew missing lease", req: renewalPreview(asStaff, unknownID, "2026-12-31", 6000),
			status: 404, code: "leasing.lease_not_found"},

		// adjustRent
		{name: "LEASE-047 save rent", req: saveRent, status: 200},
		{name: "LEASE-047 different rent from preview", req: adjustRent(asStaff, activeID, pendingID, 6100, token),
			status: 409, code: "leasing.lease_change_outdated"},
		{name: "LEASE-047 save without key", req: withoutKey,
			status: 422, code: "platform.invalid_request", field: "Idempotency-Key"},

		// renewLease
		{name: "LEASE-048 save renewal", req: renew, status: 200},
		{name: "LEASE-048 different end from preview", req: renewLease(asStaff, activeID, "2027-01-31", 6000, renewToken),
			status: 409, code: "leasing.lease_change_outdated"},
		{name: "LEASE-048 renew without key", req: renewWithoutKey,
			status: 422, code: "platform.invalid_request", field: "Idempotency-Key"},

		// voidLease
		{name: "LEASE-049 void lease", req: voidLease(asAdmin, activeID, "誤建"), status: 200},
		{name: "LEASE-049 void missing lease", req: voidLease(asStaff, unknownID, "誤建"),
			status: 404, code: "leasing.lease_not_found"},

		// voidReceipt
		{name: "LEASE-041 void receipt", req: voidReceipt(asAdmin, activeID, sampleReceiptID, "重複"), status: 200},
		{name: "LEASE-041 missing receipt", req: voidReceipt(asStaff, activeID, unknownID, "重複"),
			status: 404, code: "leasing.receipt_not_found"},

		// getLease
		{name: "LEASE-030 rent period terms", req: getLease(asStaff, activeID), status: 200, check: func(t *testing.T, body []byte) {
			var details apigen.LeaseDetails
			if json.Unmarshal(body, &details) != nil || len(details.Charges) != 1 || len(details.Receipts) != 1 {
				t.Fatalf("expected one charge and receipt: %s", body)
			}
			c, r := details.Charges[0], details.Receipts[0]
			if c.Cycle == nil || *c.Cycle != "monthly" || c.MonthlyRent == nil || *c.MonthlyRent != 5800 ||
				r.Kind != "rent" || r.Cycle == nil || *r.Cycle != "monthly" || r.StartDate == nil || r.StartDate.String() != "2026-01-01" ||
				r.EndDate == nil || r.EndDate.String() != "2026-01-31" {
				t.Errorf("wrong charge or receipt terms: %s", body)
			}
		}},
		{name: "LEASE-030 malformed lease ID", req: getLease(asStaff, "bad-id"), status: 422, code: "platform.invalid_request", field: "id"},
		{name: "LEASE-043 paid installment", req: getLease(asAdmin, activeID), status: 200, check: func(t *testing.T, body []byte) {
			var details apigen.LeaseDetails
			if json.Unmarshal(body, &details) != nil || len(details.Charges) != 1 || details.Charges[0].Status != "paid" ||
				len(details.Charges[0].AllowedActions) != 0 || len(details.Receipts) != 1 || details.Receipts[0].ChargeId != details.Charges[0].Id {
				t.Errorf("unexpected collections: %s", body)
			}
		}},
		{name: "LEASE-043 forbidden collections", req: getLease(pendingID+":", activeID), status: 403, code: "platform.forbidden"},
		{name: "LEASE-031 lease details", req: getLease(asStaff, activeID), status: 200},
		{name: "LEASE-031 missing lease", req: getLease(asAdmin, unknownID), status: 404, code: "leasing.lease_not_found"},

		// createLease
		{name: "LEASE-036 neither tenant", req: withTenant(asStaff, nil), status: 422, check: wantTenantFields(invalid("tenantId"))},
		{name: "LEASE-036 both tenants", req: tenantRequest(terms, asStaff, "both", tenant), status: 422, check: wantTenantFields(invalid("tenantId"))},
		{name: "LEASE-036 new tenant staff", req: withTenant(asStaff, tenant), status: 201, sendTwice: true},
		{name: "LEASE-036 new tenant admin", req: withTenant(asAdmin, tenant), status: 201},
		{name: "LEASE-036 new tenant scrivener", req: withTenant(activeID+":scrivener_staff", tenant), status: 403, code: "platform.forbidden"},
		{name: "LEASE-036 new tenant no role", req: withTenant(pendingID+":", tenant), status: 403, code: "platform.forbidden"},
		{name: "LEASE-036 duplicate identity", req: withTenant(asStaff, passportTenant("TESTPASSPORT")),
			status: 409, check: wantTenantFields(newTenantTaken)},
		{name: "LEASE-036 new tenant no phone", req: withTenant(asStaff, noPhone), status: 422, check: wantTenantFields(phoneRequired)},
		{name: "LEASE-036 new tenant no identity", req: withTenant(asStaff, noIdentity), status: 422, check: wantTenantFields(numberRequired)},
		{name: "LEASE-036 new tenant type only", req: withTenant(asStaff, typeOnly), status: 422, check: wantTenantFields(numberRequired)},
		{name: "LEASE-036 new tenant blank number", req: withTenant(asStaff, passportTenant(" 　 ")), status: 422, check: wantTenantFields(numberRequired)},
		{name: "LEASE-036 new tenant number only", req: withTenant(asStaff, numberOnly), status: 422, check: wantTenantFields(invalid("newTenant.identityType"))},
		{name: "LEASE-036 new tenant no phone or identity", req: withTenant(asStaff, map[string]any{"category": "person", "name": "測試", "phones": []string{}}),
			status: 422, check: wantTenantFields(phoneRequired, numberRequired)},
		{name: "LEASE-036 phone and rent errors", req: newTenantRequest(badRent, asStaff, "rent", badPhone),
			status: 422, check: wantTenantFields(invalid("newTenant.phones[0]"), invalid("monthlyRent"))},
		{name: "LEASE-036 tenant and date errors", req: newTenantRequest(badDates, asStaff, "dates", badParty),
			status: 422, check: wantTenantFields(
				apigen.FieldError{Field: "newTenant.name", Code: "leasing.party_name_required", Message: "請輸入客戶名稱"},
				apigen.FieldError{Field: "newTenant.identityNumber", Code: "leasing.party_passport_invalid", Message: "護照號碼須為 5 到 20 個英文字母或數字"},
				apigen.FieldError{Field: "newTenant.birthDate", Code: "leasing.party_birth_date_in_future", Message: "生日不可晚於今天"},
				apigen.FieldError{Field: "endDate", Code: "leasing.lease_end_before_start", Message: "到期日不可早於起租日"})},
		{name: "LEASE-035 transfer receipt", req: withReceipt(map[string]string{"method": "transfer", "receivedDate": "2025-12-31"}),
			status: 201, sendTwice: true, check: wantReceipt("transfer")},
		{name: "LEASE-035 cash receipt", req: withReceipt(map[string]string{"method": "cash", "receivedDate": "2025-12-31"}),
			status: 201, check: wantReceipt("cash")},
		{name: "LEASE-035 receipt method only", req: withReceipt(map[string]string{"method": "cash"}),
			status: 422, code: "platform.invalid_request", field: "deposit.receipt.receivedDate"},
		{name: "LEASE-035 receipt date only", req: withReceipt(map[string]string{"receivedDate": "2025-12-31"}),
			status: 422, code: "platform.invalid_request", field: "deposit.receipt.method"},
		{name: "LEASE-035 empty receipt", req: withReceipt(map[string]string{}),
			status: 422, code: "platform.invalid_request", field: "deposit.receipt.method"},
		{name: "LEASE-035 unknown receipt method", req: withReceipt(map[string]string{"method": "card", "receivedDate": "2025-12-31"}),
			status: 422, code: "platform.invalid_request", field: "deposit.receipt.method"},
		{name: "LEASE-035 malformed receipt date", req: withReceipt(map[string]string{"method": "cash", "receivedDate": "not-a-date"}),
			status: 422, code: "platform.invalid_request", field: "deposit.receipt.receivedDate"},
		{name: "LEASE-035 positive deposit", req: leaseWithDeposit(11600), status: 201, check: wantDeposit(11600)},
		{name: "LEASE-035 zero deposit", req: leaseWithDeposit(0), status: 201, check: wantDeposit(0)},
		{name: "LEASE-035 missing deposit", req: monthlyLease(activeID).requestWithDeposit(asStaff, "lease", nil),
			status: 422, code: "platform.invalid_request", field: "deposit"},
		{name: "LEASE-035 negative deposit", req: leaseWithDeposit(-1),
			status: 422, code: "platform.invalid_request", field: "deposit.amount"},
		{name: "LEASE-035 fractional deposit", req: leaseWithDeposit(1.5),
			status: 422, code: "platform.invalid_request", field: "deposit.amount"},
		{name: "LEASE-034 tenant without phone", req: leaseForTenant(passportPartyID),
			status: 422, code: leasePhoneRequired.Code, field: "tenantId", check: checkTenantProblem(leasePhoneRequired)},
		{name: "LEASE-034 tenant without identity", req: leaseForTenant(activeID),
			status: 422, code: leaseIdentityRequired.Code, field: "tenantId", check: checkTenantProblem(leaseIdentityRequired)},
		{name: "LEASE-033 create lease", req: monthlyLease(activeID).request(asStaff, "lease"), status: 201, sendTwice: true},
		{name: "LEASE-031 create lease without key", req: monthlyLease(activeID).request(asAdmin, ""),
			status: 422, code: "platform.invalid_request", field: "Idempotency-Key"},
		{name: "LEASE-024 create lease in inactive room", req: monthlyLease(inactiveID).request(asStaff, "inactive-room"),
			status: 409, code: "leasing.lease_room_inactive", field: "roomId", check: wantLeaseRefused},

		// previewRentPeriods
		{name: "LEASE-032 preview rent periods", req: rentPreview(asStaff, activeID, "2026-01-01", "2026-03-11", "monthly", 5800), status: 200},
		{name: "LEASE-032 preview unpriced cycle", req: rentPreview(asStaff, activeID, "2026-01-01", "2026-03-31", "quarterly", 5800),
			status: 409, code: "leasing.lease_cycle_not_priced", field: "cycle"},

		// deleteRoom
		{name: "LEASE-025 delete room with lease", req: deleteRoom(asAdmin, leasedRoomID), status: 409, code: "leasing.room_in_use"},
		{name: "LEASE-025 delete room admin", req: deleteRoom(asAdmin, activeID), status: 204, check: wantEmptyDelete},
		{name: "LEASE-025 delete room leasing", req: deleteRoom(asStaff, activeID), status: 403, code: "platform.forbidden"},
		{name: "LEASE-025 delete room scrivener", req: deleteRoom(activeID+":scrivener_staff", activeID), status: 403, code: "platform.forbidden"},
		{name: "LEASE-025 delete room no role", req: deleteRoom(pendingID+":", activeID), status: 403, code: "platform.forbidden"},

		// deactivateRoom and restoreRoom
		{name: "LEASE-024 deactivate room with lease", req: roomCommand(asStaff, leasedRoomID, "deactivate"), status: 409, code: "leasing.room_leased"},
		{name: "LEASE-024 deactivate available room", req: roomCommand(asStaff, activeID, "deactivate"), status: 200},
		{name: "LEASE-024 deactivate inactive room", req: roomCommand(asStaff, inactiveID, "deactivate"), status: 409, code: "leasing.room_state"},
		{name: "LEASE-024 restore inactive room", req: roomCommand(asAdmin, inactiveID, "restore"), status: 200},
		{name: "LEASE-024 restore available room", req: roomCommand(asAdmin, activeID, "restore"), status: 409, code: "leasing.room_state"},

		// listParties
		{name: "parties admin", req: contractRequest{method: "GET", path: "/parties", actor: asAdmin}, status: 200},
		{name: "parties leasing", req: contractRequest{method: "GET", path: "/parties", actor: asStaff}, status: 200},
		{name: "parties scrivener", req: contractRequest{method: "GET", path: "/parties", actor: activeID + ":scrivener_staff"}, status: 403, code: "platform.forbidden"},
		{name: "parties no role", req: contractRequest{method: "GET", path: "/parties", actor: pendingID + ":"}, status: 403, code: "platform.forbidden"},
		{name: "parties page", req: contractRequest{method: "GET", path: "/parties?page=0", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "page"},
		{name: "parties large page", req: contractRequest{method: "GET", path: "/parties?page=100001", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "page"},
		{name: "parties malformed page", req: contractRequest{method: "GET", path: "/parties?page=abc", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "page"},
		{name: "parties page size", req: contractRequest{method: "GET", path: "/parties?pageSize=101", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "pageSize"},
		{name: "parties zero page size", req: contractRequest{method: "GET", path: "/parties?pageSize=0", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "pageSize"},
		{name: "parties sort", req: contractRequest{method: "GET", path: "/parties?sort=category", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "sort"},
		{name: "parties category", req: contractRequest{method: "GET", path: "/parties?category=other", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "category"},
		{name: "parties long query", req: contractRequest{method: "GET", path: "/parties?q=" + longestName + "甲", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "q"},
		{name: "parties NUL", req: contractRequest{method: "GET", path: "/parties?q=%00", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "q"},

		// createParty
		{name: "LEASE-004 create party leasing", req: createParty(asStaff, "k", partyBody), status: 201, sendTwice: true},
		{name: "LEASE-005 create party admin", req: createParty(asAdmin, "k", `{"category":"company","name":"三和","phones":["02-123#4"]}`), status: 201},
		{name: "LEASE-004 create party scrivener", req: createParty(activeID+":scrivener_staff", "k", partyBody), status: 403, code: "platform.forbidden"},
		{name: "LEASE-004 create party no role", req: createParty(pendingID+":", "k", partyBody), status: 403, code: "platform.forbidden"},
		{name: "LEASE-004 party missing key", req: createParty(asStaff, "", partyBody), status: 422, code: "platform.invalid_request", field: "Idempotency-Key"},
		{name: "LEASE-004 party invalid key", req: createParty(asStaff, "a b", partyBody), status: 422, code: "platform.invalid_request", field: "Idempotency-Key"},
		{name: "LEASE-004 party missing category", req: createParty(asStaff, "k", `{"name":"王明","phones":[]}`), status: 422, code: "platform.invalid_request", field: "category"},
		{name: "LEASE-004 party invalid category", req: createParty(asStaff, "k", `{"category":"other","name":"王明","phones":[]}`), status: 422, code: "platform.invalid_request", field: "category"},
		{name: "LEASE-004 party missing name", req: createParty(asStaff, "k", `{"category":"person","phones":[]}`), status: 422, code: "platform.invalid_request", field: "name"},
		{name: "LEASE-004 party blank name", req: createParty(asStaff, "k", `{"category":"person","name":" 　 ","phones":[]}`), status: 422, code: "leasing.party_name_required", field: "name"},
		{name: "LEASE-004 party long name", req: createParty(asStaff, "k", `{"category":"person","name":"`+strings.Repeat("名", 51)+`","phones":[]}`), status: 422, code: "platform.invalid_request", field: "name"},

		// findPartyByIdentity
		{name: "LEASE-026 find party by identity", req: findPartyByIdentity(asStaff, "person", "passport", "TESTPASSPORT"), status: 200},
		{name: "LEASE-026 identity not found", req: findPartyByIdentity(asStaff, "person", "passport", "OTHERPASSPORT"), status: 404, code: "leasing.party_not_found"},

		// getParty and updateParty
		{name: "LEASE-004 view party leasing", req: viewParty(asStaff, activeID), status: 200, check: wantPartyActions(asStaff)},
		{name: "LEASE-004 view party admin", req: viewParty(asAdmin, activeID), status: 200, check: wantPartyActions(asAdmin)},
		{name: "LEASE-004 view party scrivener", req: viewParty(activeID+":scrivener_staff", activeID), status: 403, code: "platform.forbidden"},
		{name: "LEASE-004 view party no role", req: viewParty(pendingID+":", activeID), status: 403, code: "platform.forbidden"},
		{name: "LEASE-004 view party malformed ID", req: viewParty(asStaff, "bad"), status: 422, code: "platform.invalid_request", field: "id"},
		{name: "LEASE-004 update party leasing", req: updateParty(asStaff, activeID, partyBody), status: 200, check: wantPartyActions(asStaff)},
		{name: "LEASE-004 update party admin", req: updateParty(asAdmin, activeID, partyBody), status: 200, check: wantPartyActions(asAdmin)},
		{name: "LEASE-004 update party scrivener", req: updateParty(activeID+":scrivener_staff", activeID, partyBody), status: 403, code: "platform.forbidden"},
		{name: "LEASE-004 update party no role", req: updateParty(pendingID+":", activeID, partyBody), status: 403, code: "platform.forbidden"},
		{name: "LEASE-004 update party malformed ID", req: updateParty(asStaff, "bad", partyBody), status: 422, code: "platform.invalid_request", field: "id"},

		// getPartyIdentityNumber
		{name: "LEASE-027 view party identity", req: contractRequest{method: "GET", path: "/parties/" + passportPartyID + "/identity-number", actor: asStaff}, status: 200},
		{name: "LEASE-027 party without identity", req: contractRequest{method: "GET", path: "/parties/" + activeID + "/identity-number", actor: asStaff}, status: 404, code: "leasing.party_identity_not_found"},

		// deleteParty
		{name: "LEASE-007 delete party admin", req: deleteParty(asAdmin, activeID), status: 204, check: wantEmptyDelete},
		{name: "LEASE-007 delete party leasing", req: deleteParty(asStaff, activeID), status: 403, code: "platform.forbidden"},
		{name: "LEASE-007 delete party scrivener", req: deleteParty(activeID+":scrivener_staff", activeID), status: 403, code: "platform.forbidden"},
		{name: "LEASE-007 delete party no role", req: deleteParty(pendingID+":", activeID), status: 403, code: "platform.forbidden"},
		{name: "LEASE-007 delete party malformed ID", req: deleteParty(asAdmin, "bad"), status: 422, code: "platform.invalid_request", field: "id"},

		// listFacilities
		{name: "facilities admin", req: contractRequest{method: "GET", path: "/facilities", actor: asAdmin}, status: 200},
		{name: "facilities leasing", req: contractRequest{method: "GET", path: "/facilities", actor: asStaff}, status: 200},
		{name: "facilities scrivener", req: contractRequest{method: "GET", path: "/facilities", actor: activeID + ":scrivener_staff"}, status: 403, code: "platform.forbidden"},
		{name: "facilities no role", req: contractRequest{method: "GET", path: "/facilities", actor: pendingID + ":"}, status: 403, code: "platform.forbidden"},
		{name: "facilities page", req: contractRequest{method: "GET", path: "/facilities?page=0", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "page"},
		{name: "facilities page size", req: contractRequest{method: "GET", path: "/facilities?pageSize=101", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "pageSize"},
		{name: "facilities sort", req: contractRequest{method: "GET", path: "/facilities?sort=category", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "sort"},
		{name: "facilities category", req: contractRequest{method: "GET", path: "/facilities?category=other", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "category"},
		{name: "facilities status", req: contractRequest{method: "GET", path: "/facilities?status=pending", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "status"},
		{name: "facilities long query", req: contractRequest{method: "GET", path: "/facilities?q=" + longestName + "甲", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "q"},
		{name: "facilities NUL", req: contractRequest{method: "GET", path: "/facilities?q=%00", actor: asStaff}, status: 422, code: "platform.invalid_request", field: "q"},

		// createFacility
		{name: "LEASE-001 create leasing", req: room(facilityFullWidthSpace + facilitySpace + strings.Repeat(facilityName, facilityMaxLength) + facilitySpace + facilityFullWidthSpace), status: 201},
		{name: "LEASE-001 create admin", req: createFacility(asAdmin, facilityKey, facilityWifiBody), status: 201},
		{name: "LEASE-001 create scrivener", req: createFacility(activeID+":scrivener_staff", facilityKey, facilityWifiBody), status: 403, code: "platform.forbidden"},
		{name: "LEASE-001 create no role", req: createFacility(pendingID+":", facilityKey, facilityWifiBody), status: 403, code: "platform.forbidden"},
		{name: "LEASE-001 missing key", req: createFacility(asStaff, "", facilityWifiBody), status: 422, code: "platform.invalid_request", field: "Idempotency-Key"},
		{name: "LEASE-001 invalid key", req: createFacility(asStaff, "a b", facilityWifiBody), status: 422, code: "platform.invalid_request", field: "Idempotency-Key"},
		{name: "LEASE-001 missing category", req: createFacility(asStaff, facilityKey, `{"name":"`+facilityName+`"}`), status: 422, code: "platform.invalid_request", field: "category"},
		{name: "LEASE-001 invalid category", req: createFacility(asStaff, facilityKey, `{"category":"other","name":"`+facilityName+`"}`), status: 422, code: "platform.invalid_request", field: "category"},
		{name: "LEASE-001 missing name", req: createFacility(asStaff, facilityKey, `{"category":"room"}`), status: 422, code: "platform.invalid_request", field: "name"},
		{name: "LEASE-001 empty name", req: room(""), status: 422, code: "platform.invalid_request", field: "name"},
		{name: "LEASE-001 blank name", req: room(facilitySpace + facilityFullWidthSpace + facilitySpace), status: 422, code: "leasing.facility_name_required", field: "name"},
		{name: "LEASE-001 long name", req: room(strings.Repeat(facilityName, facilityMaxLength+1)), status: 422, code: "platform.invalid_request", field: "name"},
		{name: "LEASE-001 NUL", req: room(facilityName + `\u0000組`), status: 422, code: "leasing.facility_name_invalid", field: "name"},

		// renameFacility, deactivateFacility, restoreFacility
		{name: "LEASE-002 rename", req: renameFacility(activeID, facilityName), status: 200},
		{name: "LEASE-002 missing name", req: changeFacility(activeID, "rename", `{}`), status: 422, code: "platform.invalid_request", field: "name"},
		{name: "LEASE-002 empty name", req: renameFacility(activeID, ""), status: 422, code: "platform.invalid_request", field: "name"},
		{name: "LEASE-002 blank name", req: renameFacility(activeID, " 　 "), status: 422, code: "leasing.facility_name_required", field: "name"},
		{name: "LEASE-002 long name", req: renameFacility(activeID, strings.Repeat(facilityName, facilityMaxLength+1)), status: 422, code: "platform.invalid_request", field: "name"},
		{name: "LEASE-002 NUL", req: renameFacility(activeID, facilityName+"\x00組"), status: 422, code: "leasing.facility_name_invalid", field: "name"},
		{name: "LEASE-002 rename malformed ID", req: renameFacility("bad", facilityName), status: 422, code: "platform.invalid_request", field: "id"},
		{name: "LEASE-002 deactivate", req: changeFacility(activeID, "deactivate", ""), status: 200},
		{name: "LEASE-002 deactivate malformed ID", req: changeFacility("bad", "deactivate", ""), status: 422, code: "platform.invalid_request", field: "id"},
		{name: "LEASE-002 restore", req: changeFacility(inactiveID, "restore", ""), status: 200},
		{name: "LEASE-002 restore malformed ID", req: changeFacility("bad", "restore", ""), status: 422, code: "platform.invalid_request", field: "id"},

		// listUsers
		{name: "listUsers with defaults", req: contractRequest{method: "GET", path: "/users", actor: asAdmin}, status: 200},
		{name: "listUsers with every parameter", req: contractRequest{method: "GET", path: "/users?page=2&pageSize=1&sort=-createdAt&q=estate&status=active", actor: asAdmin}, status: 200},
		{name: "listUsers page 0", req: contractRequest{method: "GET", path: "/users?page=0", actor: asAdmin}, status: 422, code: "platform.invalid_request", field: "page"},
		{name: "listUsers last page", req: contractRequest{method: "GET", path: "/users?page=100000&pageSize=100", actor: asAdmin}, status: 200},
		{name: "listUsers page too large", req: contractRequest{method: "GET", path: "/users?page=500000000000000000&pageSize=20", actor: asAdmin}, status: 422, code: "platform.invalid_request", field: "page"},
		{name: "listUsers page not a number", req: contractRequest{method: "GET", path: "/users?page=abc", actor: asAdmin}, status: 422, code: "platform.invalid_request", field: "page"},
		{name: "listUsers page size not a number", req: contractRequest{method: "GET", path: "/users?pageSize=abc", actor: asAdmin}, status: 422, code: "platform.invalid_request", field: "pageSize"},
		{name: "listUsers page size 101", req: contractRequest{method: "GET", path: "/users?pageSize=101", actor: asAdmin}, status: 422, code: "platform.invalid_request", field: "pageSize"},
		{name: "listUsers unknown sort", req: contractRequest{method: "GET", path: "/users?sort=name", actor: asAdmin}, status: 422, code: "platform.invalid_request", field: "sort"},
		{name: "listUsers unknown status", req: contractRequest{method: "GET", path: "/users?status=deleted", actor: asAdmin}, status: 422, code: "platform.invalid_request", field: "status"},
		{name: "listUsers search too long", req: contractRequest{method: "GET", path: "/users?q=" + strings.Repeat("a", 101), actor: asAdmin}, status: 422, code: "platform.invalid_request", field: "q"},
		{name: "listUsers search with NUL", req: contractRequest{method: "GET", path: "/users?q=%00", actor: asAdmin}, status: 422, code: "platform.invalid_request", field: "q"},
		{name: "listUsers not logged in", req: contractRequest{method: "GET", path: "/users", actor: asNone}, status: 401, code: "platform.unauthenticated"},
		{name: "listUsers without permission", req: contractRequest{method: "GET", path: "/users", actor: asStaff}, status: 403, code: "platform.forbidden"},

		// getUser
		{name: "getUser", req: contractRequest{method: "GET", path: user + activeID, actor: asAdmin}, status: 200},
		{name: "getUser oneself", req: contractRequest{method: "GET", path: user + adminID, actor: asAdmin}, status: 200,
			check: wantActions([]apigen.UserAction{apigen.PlatformUserUpdate, apigen.PlatformUserAssignRoles}, false)},
		{name: "getUser unknown", req: contractRequest{method: "GET", path: user + unknownID, actor: asAdmin}, status: 404, code: "platform.user_not_found"},
		{name: "getUser malformed ID", req: contractRequest{method: "GET", path: user + "not-a-uuid", actor: asAdmin}, status: 422, code: "platform.invalid_request", field: "id"},
		{name: "getUser without permission", req: contractRequest{method: "GET", path: user + activeID, actor: asStaff}, status: 403, code: "platform.forbidden"},

		// createUser
		{name: "createUser, and again with the same key", req: contractRequest{method: "POST", path: "/users", actor: asAdmin, idempotencyKey: "k1", body: newUser},
			status: 201, sendTwice: true,
			check: wantActions([]apigen.UserAction{apigen.PlatformUserUpdate, apigen.PlatformUserDeactivate, apigen.PlatformUserAssignRoles}, true)},
		{name: "createUser without Idempotency-Key", req: contractRequest{method: "POST", path: "/users", actor: asAdmin, body: newUser}, status: 422, code: "platform.invalid_request", field: "Idempotency-Key"},
		{name: "createUser longest Idempotency-Key", req: contractRequest{method: "POST", path: "/users", actor: asAdmin, idempotencyKey: strings.Repeat("k", 199) + "~", body: newUser}, status: 201},
		{name: "createUser Idempotency-Key too long", req: contractRequest{method: "POST", path: "/users", actor: asAdmin, idempotencyKey: strings.Repeat("k", 201), body: newUser}, status: 422, code: "platform.invalid_request", field: "Idempotency-Key"},
		{name: "createUser Idempotency-Key not ASCII", req: contractRequest{method: "POST", path: "/users", actor: asAdmin, idempotencyKey: "鍵-1", body: newUser}, status: 422, code: "platform.invalid_request", field: "Idempotency-Key"},
		{name: "createUser Idempotency-Key with a space", req: contractRequest{method: "POST", path: "/users", actor: asAdmin, idempotencyKey: "k 1", body: newUser}, status: 422, code: "platform.invalid_request", field: "Idempotency-Key"},
		{name: "createUser malformed body", req: contractRequest{method: "POST", path: "/users", actor: asAdmin, idempotencyKey: "k1", body: `{"email":`}, status: 422, code: "platform.invalid_request"},
		{name: "createUser unknown field", req: contractRequest{method: "POST", path: "/users", actor: asAdmin, idempotencyKey: "k1", body: `{"email":"new@estate.tw","displayName":"A","roles":["admin"]}`}, status: 422, code: "platform.invalid_request"},
		{name: "createUser missing field", req: contractRequest{method: "POST", path: "/users", actor: asAdmin, idempotencyKey: "k1", body: `{"email":"new@estate.tw"}`}, status: 422, code: "platform.invalid_request"},
		{name: "createUser breaks the rules", req: contractRequest{method: "POST", path: "/users", actor: asAdmin, idempotencyKey: "k1", body: `{"email":"new@gmail.com","displayName":" "}`}, status: 422, code: "platform.user_email_domain_not_allowed"},
		{name: "createUser longest display name", req: contractRequest{method: "POST", path: "/users", actor: asAdmin, idempotencyKey: "k1", body: `{"email":"new@estate.tw","displayName":"` + longestName + `"}`}, status: 201},
		{name: "createUser display name too long", req: contractRequest{method: "POST", path: "/users", actor: asAdmin, idempotencyKey: "k1", body: `{"email":"new@estate.tw","displayName":"` + longestName + `名"}`}, status: 422, code: "platform.invalid_request", field: "displayName"},
		{name: "createUser empty display name", req: contractRequest{method: "POST", path: "/users", actor: asAdmin, idempotencyKey: "k1", body: `{"email":"new@estate.tw","displayName":""}`}, status: 422, code: "platform.invalid_request", field: "displayName"},
		{name: "createUser display name with only spaces", req: contractRequest{method: "POST", path: "/users", actor: asAdmin, idempotencyKey: "k1", body: `{"email":"new@estate.tw","displayName":"   "}`}, status: 422, code: "platform.user_name_required", field: "displayName"},
		{name: "createUser display name with NUL", req: contractRequest{method: "POST", path: "/users", actor: asAdmin, idempotencyKey: "k1", body: `{"email":"new@estate.tw","displayName":"A\u0000B"}`}, status: 422, code: "platform.user_name_invalid", field: "displayName"},
		{name: "createUser empty email", req: contractRequest{method: "POST", path: "/users", actor: asAdmin, idempotencyKey: "k1", body: `{"email":"","displayName":"A"}`}, status: 422, code: "platform.invalid_request", field: "email"},
		{name: "createUser email taken", req: contractRequest{method: "POST", path: "/users", actor: asAdmin, idempotencyKey: "k1", body: `{"email":"active@estate.tw","displayName":"A"}`}, status: 409, code: "platform.user_email_taken"},
		{name: "createUser not logged in", req: contractRequest{method: "POST", path: "/users", actor: asNone, idempotencyKey: "k1", body: newUser}, status: 401, code: "platform.unauthenticated"},
		{name: "createUser without permission", req: contractRequest{method: "POST", path: "/users", actor: asStaff, idempotencyKey: "k1", body: newUser}, status: 403, code: "platform.forbidden"},

		// updateUser
		{name: "updateUser", req: contractRequest{method: "PUT", path: user + pendingID, actor: asAdmin, body: `{"email":"renamed@estate.tw","displayName":"改名"}`}, status: 200},
		{name: "updateUser email after the first login", req: contractRequest{method: "PUT", path: user + activeID, actor: asAdmin, body: `{"email":"other@estate.tw","displayName":"員工"}`}, status: 409, code: "platform.user_email_locked"},
		{name: "updateUser email taken", req: contractRequest{method: "PUT", path: user + pendingID, actor: asAdmin, body: `{"email":"active@estate.tw","displayName":"新人"}`}, status: 409, code: "platform.user_email_taken"},
		{name: "updateUser breaks the rules", req: contractRequest{method: "PUT", path: user + activeID, actor: asAdmin, body: `{"email":"active@estate.tw","displayName":" "}`}, status: 422, code: "platform.user_name_required"},
		{name: "updateUser email too long", req: contractRequest{method: "PUT", path: user + pendingID, actor: asAdmin, body: `{"email":"` + strings.Repeat("a", 245) + `@estate.tw","displayName":"新人"}`}, status: 422, code: "platform.invalid_request", field: "email"},
		{name: "updateUser malformed body", req: contractRequest{method: "PUT", path: user + activeID, actor: asAdmin, body: `[]`}, status: 422, code: "platform.invalid_request"},
		{name: "updateUser unknown", req: contractRequest{method: "PUT", path: user + unknownID, actor: asAdmin, body: `{"email":"x@estate.tw","displayName":"X"}`}, status: 404, code: "platform.user_not_found"},
		{name: "updateUser without permission", req: contractRequest{method: "PUT", path: user + activeID, actor: asStaff, body: `{"email":"active@estate.tw","displayName":"X"}`}, status: 403, code: "platform.forbidden"},

		// deactivateUser
		{name: "deactivateUser", req: contractRequest{method: "POST", path: user + activeID + "/deactivate", actor: asAdmin}, status: 200,
			check: wantActions([]apigen.UserAction{apigen.PlatformUserUpdate}, false)},
		{name: "deactivateUser oneself", req: contractRequest{method: "POST", path: user + adminID + "/deactivate", actor: asAdmin}, status: 422, code: "platform.user_self_deactivation"},
		{name: "deactivateUser already inactive", req: contractRequest{method: "POST", path: user + inactiveID + "/deactivate", actor: asAdmin}, status: 409, code: "platform.user_already_inactive"},
		{name: "deactivateUser unknown", req: contractRequest{method: "POST", path: user + unknownID + "/deactivate", actor: asAdmin}, status: 404, code: "platform.user_not_found"},
		{name: "deactivateUser without permission", req: contractRequest{method: "POST", path: user + pendingID + "/deactivate", actor: asStaff}, status: 403, code: "platform.forbidden"},

		// assignUserRoles
		{name: "assignUserRoles", req: contractRequest{method: "PUT", path: user + activeID + "/roles", actor: asAdmin, body: `{"roles":["leasing_staff","admin"]}`}, status: 200},
		{name: "assignUserRoles unknown role", req: contractRequest{method: "PUT", path: user + activeID + "/roles", actor: asAdmin, body: `{"roles":["boss"]}`}, status: 422, code: "platform.invalid_request"},
		{name: "assignUserRoles own admin role", req: contractRequest{method: "PUT", path: user + adminID + "/roles", actor: asAdmin, body: `{"roles":[]}`}, status: 422, code: "platform.user_self_admin_removal"},
		{name: "assignUserRoles inactive", req: contractRequest{method: "PUT", path: user + inactiveID + "/roles", actor: asAdmin, body: `{"roles":["admin"]}`}, status: 409, code: "platform.user_inactive_roles"},
		{name: "assignUserRoles unknown", req: contractRequest{method: "PUT", path: user + unknownID + "/roles", actor: asAdmin, body: `{"roles":[]}`}, status: 404, code: "platform.user_not_found"},
		{name: "assignUserRoles without permission", req: contractRequest{method: "PUT", path: user + activeID + "/roles", actor: asStaff, body: `{"roles":[]}`}, status: 403, code: "platform.forbidden"},

		// listRoles
		{name: "listRoles", req: contractRequest{method: "GET", path: "/roles", actor: asAdmin}, status: 200},
		{name: "listRoles not logged in", req: contractRequest{method: "GET", path: "/roles", actor: asNone}, status: 401, code: "platform.unauthenticated"},
		{name: "listRoles without permission", req: contractRequest{method: "GET", path: "/roles", actor: asStaff}, status: 403, code: "platform.forbidden"},
	}
}

// wantActions checks the allowed actions and emailEditable of a User.
func wantActions(actions []apigen.UserAction, emailEditable bool) func(*testing.T, []byte) {
	return func(t *testing.T, body []byte) {
		t.Helper()
		var u apigen.User
		if err := json.Unmarshal(body, &u); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(u.AllowedActions, actions) || u.EmailEditable != emailEditable {
			t.Errorf("allowedActions = %v, emailEditable = %v; want %v, %v", u.AllowedActions, u.EmailEditable, actions, emailEditable)
		}
	}
}

// contractServer is the whole server on in-memory stores.
type contractServer struct {
	handler http.Handler
	users   *memUsers
}

type sampleFacilities struct{}

func (sampleFacilities) ListFacilities(context.Context, leasing.FacilityFilter) (leasing.FacilityPage, error) {
	item := leasing.Facility{ID: activeID, Name: "床組", Category: "room", Status: "active"}
	return leasing.FacilityPage{Items: []leasing.Facility{item}, Total: 1}, nil
}

func (sampleFacilities) CreateFacility(_ context.Context, category domain.Category, name string) (leasing.Facility, error) {
	return leasing.Facility{ID: activeID, Name: name, Category: category, Status: domain.Active}, nil
}

func (sampleFacilities) LockFacilityByID(_ context.Context, id string) (leasing.Facility, error) {
	status := domain.Active
	if id == inactiveID {
		status = domain.Inactive
	}
	return leasing.Facility{ID: id, Name: "床組", Category: domain.Room, Status: status}, nil
}

func (sampleFacilities) UpdateFacilityStatus(context.Context, string, domain.Status) error {
	return nil
}

func TestLEASE_001_CreatePermissionAndMe(t *testing.T) {
	const action = "leasing.facility.create"
	if usecase.Matrix()[action].Audit != usecase.Audited {
		t.Errorf("%s must be audited", action)
	}
	s := newContractServer(t)
	for _, role := range []usecase.Role{usecase.RoleLeasingStaff, usecase.RoleAdmin, usecase.RoleScrivenerStaff} {
		want := role == usecase.RoleLeasingStaff || role == usecase.RoleAdmin
		actor := usecase.Actor{UserID: activeID, Roles: []usecase.Role{role}}
		if usecase.Allowed(actor, action) != want {
			t.Errorf("matrix: %s allowed for %s, want %t", action, role, want)
		}
		_, rec := s.send(contractRequest{method: "GET", path: "/me", actor: activeID + ":" + string(role)})
		var me apigen.Me
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &me) != nil || slices.Contains(me.AllowedActions, action) != want {
			t.Errorf("/me as %s = %d %s, want %s present = %t", role, rec.Code, rec.Body, action, want)
		}
	}
}

const passportPartyID = "00000000-0000-4000-8000-000000000027"

type contractParties struct {
	sampleParties
	identities *identitynumber.Protector
}

func (p contractParties) PartyByID(ctx context.Context, id string) (leasing.Party, error) {
	if id != passportPartyID {
		return p.sampleParties.PartyByID(ctx, id)
	}
	ciphertext, err := p.identities.Encrypt("TESTPASSPORT")
	if err != nil {
		return leasing.Party{}, err
	}
	return leasing.Party{ID: id, Category: domain.Person, IdentityType: "passport", IdentityCiphertext: ciphertext}, nil
}

const unreferencedPartyID = "00000000-0000-4000-8000-000000000034"

func (p contractParties) LockPartyByID(ctx context.Context, id string) (leasing.Party, error) {
	item, err := p.PartyByID(ctx, id)
	switch id {
	case inactiveID:
		item.IdentityType = "business_id"
		item.IdentityCiphertext, err = p.identities.Encrypt("00001274")
	case unreferencedPartyID:
		item.Category, item.Name, item.Phones = domain.Person, "王明", []string{"9"}
		item.IdentityType = "passport"
		item.IdentityCiphertext, err = p.identities.Encrypt("TESTLEASE")
	}
	return item, err
}

// The receipt insert returns its ID and the display name of the logged-in handler.
func (sampleLeases) InsertDepositReceipt(_ context.Context, _ leasing.Lease, handlerID string, _ time.Time) (string, string, error) {
	for _, person := range contractPeople() {
		if person.ID == handlerID {
			return "00000000-0000-4000-8000-000000000035", person.DisplayName, nil
		}
	}
	return "", "", fmt.Errorf("unknown receipt handler %s", handlerID)
}

func newContractServer(t *testing.T) *contractServer {
	t.Helper()
	users := newMemUsers(contractPeople()...)
	box, err := secretbox.FromBase64(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{3}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	identities := identitynumber.New(box, [32]byte{4})
	handler, err := server.New(server.Config{
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		Deps:           usecase.NewDeps(passTx{}, nopAudit{}, newMemKeys(), time.Now),
		AllowedDomains: []string{"estate.tw"},
		Users:          users,
		Facilities:     sampleFacilities{},
		Parties:        contractParties{identities: identities},
		Properties:     sampleProperties{},
		Rooms:          sampleRooms{},
		Leases:         sampleLeases{parties: contractParties{identities: identities}},
		Ready:          func(context.Context) error { return nil },
		Authenticate:   authenticateFromHeader,

		IdentityNumbers: identities,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &contractServer{handler: handler, users: users}
}

func (s *contractServer) send(r contractRequest) (*http.Request, *httptest.ResponseRecorder) {
	var body io.Reader
	if r.body != "" {
		body = strings.NewReader(r.body)
	}
	req := httptest.NewRequest(r.method, "/api/v1"+r.path, body)
	if r.body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if r.actor != "" {
		req.Header.Set(testActorHeader, r.actor)
	}
	if r.idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", r.idempotencyKey)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	return req, rec
}

// contract is the loaded contract and a router that finds its operations.
type contract struct {
	spec   *openapi3.T
	router routers.Router
}

func loadContract(t *testing.T) contract {
	t.Helper()
	spec, err := openapi3.NewLoader().LoadFromFile(contractFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := spec.Validate(context.Background()); err != nil {
		t.Fatalf("%s is not a valid OpenAPI document: %v", contractFile, err)
	}
	router, err := gorillamux.NewRouter(spec)
	if err != nil {
		t.Fatal(err)
	}
	return contract{spec: spec, router: router}
}

// validate checks a response against the operation that req addresses and
// returns that operation's ID. An error must also be a Problem whose status
// is the response's and whose instance is the request ID: the schema
// cannot relate the body to the response.
func (c contract) validate(t *testing.T, req *http.Request, rec *httptest.ResponseRecorder) string {
	t.Helper()
	route, params, err := c.router.FindRoute(req)
	if err != nil {
		t.Fatalf("%s %s is not an operation of the contract: %v", req.Method, req.URL, err)
	}
	// ValidateResponse accepts HEAD responses and the statuses 301, 304,
	// 307, and 308 without checking them. No operation returns those, so
	// a test seeing one has gone wrong rather than passed.
	if req.Method == http.MethodHead || (rec.Code >= 300 && rec.Code < 400) {
		t.Fatalf("%s %s = %d, which the contract validator would not check", req.Method, req.URL, rec.Code)
	}
	in := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route},
		Status:                 rec.Code,
		Header:                 rec.Header(),
		Body:                   io.NopCloser(bytes.NewReader(rec.Body.Bytes())),
		Options:                &openapi3filter.Options{IncludeResponseStatus: true},
	}
	if err := openapi3filter.ValidateResponse(context.Background(), in); err != nil {
		t.Errorf("response does not match the contract: %v\nbody: %s", err, rec.Body)
	}
	if rec.Code >= 400 {
		p := decodeProblem(t, rec)
		if p.Status != rec.Code {
			t.Errorf("problem status = %d, want the response status %d", p.Status, rec.Code)
		}
		if id := rec.Header().Get("X-Request-Id"); id == "" || p.Instance == nil || *p.Instance != id {
			t.Errorf("problem instance = %v, want the request ID %q", p.Instance, id)
		}
	}
	return route.Operation.OperationID
}

func TestLEASE_014_CreateLeaseEndedPropertyContract(t *testing.T) {
	s := endedPropertyLeaseServer(t)
	req, rec := s.send(monthlyLease(activeID).request(asStaff, "ended-property"))
	loadContract(t).validate(t, req, rec)
	if rec.Code != 409 {
		t.Fatalf("got %d %s, want 409", rec.Code, rec.Body)
	}
	wantLeaseRefused(t, rec.Body.Bytes())
	p := decodeProblem(t, rec)
	if p.Code != "leasing.lease_property_ended" || p.Errors == nil || len(*p.Errors) != 1 || (*p.Errors)[0].Field != "roomId" {
		t.Errorf("want property conflict on roomId, got %s", rec.Body)
	}
}

func TestContract(t *testing.T) {
	c := loadContract(t)
	// exercised[operationID] records whether a success (true) and an error
	// (false) of the operation were seen.
	exercised := map[string]map[bool]bool{}
	for _, tc := range contractCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			s := newContractServer(t)
			req, rec := s.send(tc.req)
			op := c.validate(t, req, rec)
			if exercised[op] == nil {
				exercised[op] = map[bool]bool{}
			}
			exercised[op][rec.Code < 400] = true

			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tc.status, rec.Body)
			}
			if tc.code != "" {
				p := decodeProblem(t, rec)
				if p.Code != tc.code {
					t.Errorf("problem code = %s, want %s", p.Code, tc.code)
				}
				if tc.field != "" && (p.Errors == nil || !slices.ContainsFunc(*p.Errors, func(e apigen.FieldError) bool { return e.Field == tc.field })) {
					t.Errorf("problem errors = %s, want one at %s", rec.Body, tc.field)
				}
			}
			if tc.check != nil {
				tc.check(t, rec.Body.Bytes())
			}
			if tc.sendTwice {
				req, again := s.send(tc.req)
				c.validate(t, req, again)
				if again.Code != rec.Code || again.Body.String() != rec.Body.String() {
					t.Errorf("sent again: %d %s, want the first response %d %s", again.Code, again.Body, rec.Code, rec.Body)
				}
			}
		})
	}

	for path, item := range c.spec.Paths.Map() {
		for method, op := range item.Operations() {
			if !exercised[op.OperationID][true] || !exercised[op.OperationID][false] {
				t.Errorf("%s %s (%s): the contract tests must send it at least one request that succeeds and one that fails; got %v",
					method, path, op.OperationID, exercised[op.OperationID])
			}
		}
	}
}

// Every list parameter reaches the store: each value below differs from
// its default, so a handler that drops any of them fails.
func TestListParametersReachTheStore(t *testing.T) {
	s := newContractServer(t)
	_, rec := s.send(contractRequest{method: "GET", path: "/users?page=2&pageSize=1&sort=-createdAt&q=estate&status=active", actor: asAdmin})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body %s", rec.Code, rec.Body)
	}
	want := platformapp.UserFilter{
		Query: "estate", Status: "active", Page: 2, PageSize: 1,
		Sort: platformapp.UserSort{Key: platformapp.UserSortCreatedAt, Descending: true},
	}
	if s.users.lastFilter != want {
		t.Errorf("store got filter %+v, want %+v", s.users.lastFilter, want)
	}
}

// A list request without parameters gets the defaults the contract
// declares.
func TestListDefaultsAreTheContractDefaults(t *testing.T) {
	c := loadContract(t)
	op := c.spec.Paths.Value("/users").Get
	defaults := map[string]any{}
	for _, p := range op.Parameters {
		if d := p.Value.Schema.Value.Default; d != nil {
			defaults[p.Value.Name] = d
		}
	}

	s := newContractServer(t)
	_, rec := s.send(contractRequest{method: "GET", path: "/users", actor: asAdmin})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; body %s", rec.Code, rec.Body)
	}
	var list apigen.UserList
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	sort := string(s.users.lastFilter.Sort.Key)
	if s.users.lastFilter.Sort.Descending {
		sort = "-" + sort
	}
	got := map[string]any{"page": float64(list.Page), "pageSize": float64(list.PageSize), "sort": sort}
	for name, want := range defaults {
		if got[name] != want {
			t.Errorf("default %s = %v, want %v as in the contract", name, got[name], want)
		}
	}
	if len(defaults) != len(got) {
		t.Errorf("contract defaults %v, checked %v; check every default", defaults, got)
	}
}

// Run the same requests against a party with no lease here and against a
// persisted tenant in the integration suite.
func tenantPartyContractCases(id string) []contractCase {
	return []contractCase{
		{name: "LEASE-034 remove phones", req: updateParty(asAdmin, id, removeTenantPhones),
			status: 422, code: tenantPhoneRequired.Code, field: "phones", check: checkTenantProblem(tenantPhoneRequired)},
		{name: "LEASE-034 clear identity", req: updateParty(asAdmin, id, clearTenantIdentity),
			status: 422, code: tenantIdentityRequired.Code, field: "identityType", check: checkTenantProblem(tenantIdentityRequired)},
		{name: "LEASE-007 delete tenant", req: deleteParty(asAdmin, id),
			status: 409, code: partyHasLease.Code, check: checkTenantProblem(partyHasLease)},
	}
}

func TestLEASE_034_PartyWithoutLeaseContract(t *testing.T) {
	c := loadContract(t)
	for _, tc := range tenantPartyContractCases(unreferencedPartyID) {
		t.Run(tc.name, func(t *testing.T) {
			req, rec := newContractServer(t).send(tc.req)
			c.validate(t, req, rec)
			want := 200
			if req.Method == "DELETE" {
				want = 204
			}
			if rec.Code != want {
				t.Fatalf("unreferenced party = %d %s, want %d", rec.Code, rec.Body, want)
			}
		})
	}
}

func wantRoomWithoutMeter(t *testing.T, body []byte) {
	t.Helper()
	var room map[string]any
	if json.Unmarshal(body, &room) != nil || room["hasMeter"] != false {
		t.Errorf("want hasMeter=false, got %s", body)
	}
}

func TestLEASE_051_RoomMeterContract(t *testing.T) {
	schemas := loadContract(t).spec.Components.Schemas
	for _, name := range []string{"NewRoom", "RoomUpdate", "Room"} {
		room := schemas[name].Value
		field := room.Properties["hasMeter"]
		if !slices.Contains(room.Required, "hasMeter") || field == nil || !field.Value.Type.Is("boolean") || field.Value.Nullable {
			t.Errorf("%s must require a non-null boolean hasMeter", name)
		}
	}
}

func TestLEASE_049_RoomHistoryContract(t *testing.T) {
	s := newContractServer(t)
	c := loadContract(t)
	t.Run("room without voided leases", func(t *testing.T) {
		req, rec := s.send(viewRoom(asStaff, leasedRoomID))
		c.validate(t, req, rec)
		var room struct{ VoidedLeases []json.RawMessage }
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &room) != nil || room.VoidedLeases == nil || len(room.VoidedLeases) != 0 {
			t.Errorf("want 200 with an empty voidedLeases array, got %d %s", rec.Code, rec.Body)
		}
	})
	t.Run("room history forbidden", func(t *testing.T) {
		req, rec := s.send(viewRoom(pendingID+":", leasedRoomID))
		c.validate(t, req, rec)
		if rec.Code != 403 || decodeProblem(t, rec).Code != "platform.forbidden" {
			t.Errorf("want 403 platform.forbidden, got %d %s", rec.Code, rec.Body)
		}
	})
}

type voidedLeaseCase struct {
	name   string
	req    contractRequest
	status int
	code   string
	check  func(*testing.T, []byte)
}

// Exercise the same operations against missing and persisted voided leases.
func voidedLeaseContractCases(id, charge, receipt string) []voidedLeaseCase {
	const code = "leasing.lease_already_voided"
	return []voidedLeaseCase{
		{name: "LEASE-049 read voided lease", req: getLease(asAdmin, id), status: 200, check: func(t *testing.T, body []byte) {
			var got apigen.LeaseDetails
			if json.Unmarshal(body, &got) != nil || got.Id.String() != id || got.Status != "voided" ||
				len(got.Charges) != 3 || len(got.Receipts) != 1 || got.Receipts[0].Id.String() != receipt {
				t.Fatalf("unexpected voided lease: %s", body)
			}
			empty := func(actions []string) {
				t.Helper()
				if actions == nil || len(actions) != 0 {
					t.Errorf("want empty allowedActions, got %s", body)
				}
			}
			empty(got.AllowedActions)
			for _, c := range got.Charges {
				empty(c.AllowedActions)
			}
			empty(got.Receipts[0].AllowedActions)
		}},
		{name: "LEASE-049 collect", req: createReceipts(id, "collect", "cash", "2026-01-01", receiptItem{charge, 100, false}), status: 409, code: code},
		{name: "LEASE-049 void receipt", req: voidReceipt(asAdmin, id, receipt, "重複"), status: 409, code: code},
		{name: "LEASE-049 adjust", req: adjustCharge(asStaff, id, charge, 5500), status: 409, code: code},
		{name: "LEASE-049 before unknown item and future date", req: createReceipts(id, "future", "cash", "2099-01-01", receiptItem{unknownID, 1, false}), status: 409, code: code},
		{name: "LEASE-049 before missing receipt", req: voidReceipt(asStaff, id, unknownID, "重複"), status: 409, code: code},
		{name: "LEASE-049 before missing charge", req: adjustCharge(asAdmin, id, unknownID, 100), status: 409, code: code},
	}
}

func TestLEASE_049_MissingLeaseContract(t *testing.T) {
	checkMissingLease(t, newContractServer(t))
}

func checkMissingLease(t *testing.T, s *contractServer) {
	t.Helper()
	c := loadContract(t)
	for _, tc := range voidedLeaseContractCases(unknownID, pendingID, sampleReceiptID) {
		t.Run(tc.req.method+" "+tc.req.path, func(t *testing.T) {
			r := tc.req
			if r.idempotencyKey != "" {
				r.idempotencyKey = "missing-" + r.idempotencyKey
			}
			req, rec := s.send(r)
			op := c.validate(t, req, rec)
			want := map[string]string{
				"getLease": "leasing.lease_not_found", "createReceipts": "leasing.lease_not_found",
				"voidReceipt": "leasing.receipt_not_found", "adjustCharge": "leasing.charge_not_found",
			}[op]
			if want == "" || rec.Code != 404 || decodeProblem(t, rec).Code != want {
				t.Errorf("%s = %d %s, want 404 %s", op, rec.Code, rec.Body, want)
			}
		})
	}
}

type adjustedRentLeases struct {
	sampleLeases
	februaryPaid bool
}

func (s adjustedRentLeases) LeaseRentSchedule(ctx context.Context, id string) (leasing.RentSchedule, error) {
	schedule, err := s.sampleLeases.LeaseRentSchedule(ctx, id)
	if err != nil {
		return leasing.RentSchedule{}, err
	}
	january := schedule.Charges[0]
	january.Cycle, january.BillingHalfMonths = domain.Monthly, 2
	january.FullPeriodStartDate = january.StartDate
	february := january
	february.ChargeID = inactiveID
	february.StartDate = domain.Date{Year: 2026, Month: 2, Day: 1}
	february.DueDate, february.FullPeriodStartDate = february.StartDate, february.StartDate
	february.EndDate = domain.Date{Year: 2026, Month: 2, Day: 28}
	january.Adjusted, january.AmountDue = true, 5000
	schedule.Adjustments = 1
	if s.februaryPaid {
		february.ReceiptCount, schedule.Receipts = 1, 1
	}
	schedule.Charges = []domain.RentCharge{january, february}
	return schedule, nil
}

func TestLEASE_047_AdjustedStartContract(t *testing.T) {
	c := loadContract(t)
	for _, tc := range []struct {
		name    string
		paid    bool
		monthly int
	}{
		{"LEASE-047 February adjustable", false, 6000},
		{"LEASE-047 February paid with different rent", true, 6000},
		{"LEASE-047 February paid with identical rent", true, 5800},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, err := server.New(server.Config{
				Logger: slog.New(slog.DiscardHandler), Authenticate: authenticateFromHeader,
				Deps:  usecase.NewDeps(passTx{}, nopAudit{}, newMemKeys(), time.Now),
				Users: newMemUsers(contractPeople()...), Facilities: sampleFacilities{}, Parties: sampleParties{},
				Properties: sampleProperties{}, Rooms: sampleRooms{}, Leases: adjustedRentLeases{februaryPaid: tc.paid},
			})
			if err != nil {
				t.Fatal(err)
			}
			s := contractServer{handler: h}
			// Saving rechecks eligibility before comparing the preview token.
			token := "outdated"
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				request := adjustmentPreview(asStaff, activeID, pendingID, tc.monthly)
				if method == http.MethodPost {
					request = adjustRent(asStaff, activeID, pendingID, tc.monthly, token)
				}
				req, rec := s.send(request)
				c.validate(t, req, rec)
				if tc.paid {
					want := apigen.FieldError{Field: "fromChargeId", Code: "leasing.no_adjustable_rent_period",
						Message: "所選期別之後都已收款或手動調整過，沒有可以調整的期別"}
					if rec.Code != 422 {
						t.Errorf("%s = %d %s, want 422", method, rec.Code, rec.Body)
						continue
					}
					p := decodeProblem(t, rec)
					if p.Code != want.Code || p.Title != want.Message || p.Errors == nil || !slices.Equal(*p.Errors, []apigen.FieldError{want}) {
						t.Errorf("%s = %s, want only %+v", method, rec.Body, want)
					}
					continue
				}
				var got apigen.LeasePreview
				if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.PreviewToken == "" ||
					len(got.KeptAdjustedChargeIds) != 1 || got.KeptAdjustedChargeIds[0].String() != pendingID ||
					len(got.ReplacedChargeIds) != 1 || got.ReplacedChargeIds[0].String() != inactiveID ||
					len(got.NewPeriods) != 1 || got.NewPeriods[0].AmountDue != 6000 || got.TotalAmount != 11000 {
					t.Fatalf("%s = %d %s, want January kept and February adjusted", method, rec.Code, rec.Body)
				}
				token = got.PreviewToken
			}
		})
	}
}
