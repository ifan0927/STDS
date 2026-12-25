package server_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	leasing "stds/backend/internal/leasing/application"
	platformapp "stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/server"
)

// recordingParties records the filters the party list reaches the store with.
type recordingParties struct {
	sampleParties
	filters []leasing.PartyFilter
}

func (p *recordingParties) ListParties(ctx context.Context, f leasing.PartyFilter) (leasing.PartyPage, error) {
	p.filters = append(p.filters, f)
	return p.sampleParties.ListParties(ctx, f)
}

// recordingRooms counts how often the room list reaches the store.
type recordingRooms struct{ calls int }

func (r *recordingRooms) ListRooms(context.Context, leasing.RoomFilter) (leasing.RoomPage, error) {
	r.calls++
	return leasing.RoomPage{}, nil
}

func newQueryServer(t *testing.T, parties *recordingParties, rooms *recordingRooms) *contractServer {
	t.Helper()
	users := newMemUsers(contractPeople()...)
	handler, err := server.New(server.Config{
		Logger:         slog.New(slog.NewTextHandler(io.Discard, nil)),
		Deps:           usecase.NewDeps(passTx{}, nopAudit{}, newMemKeys(), time.Now),
		AllowedDomains: []string{"estate.tw"},
		Users:          users,
		Facilities:     sampleFacilities{},
		Parties:        parties,
		Properties:     sampleProperties{},
		Rooms:          rooms,
		Ready:          func(context.Context) error { return nil },
		Authenticate:   authenticateFromHeader,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &contractServer{handler: handler, users: users}
}

// An unencoded ";" in a search is text, the same as %3B. The generated
// handler binds parameters before its middlewares run, so handling the ";"
// in a generated middleware would be too late: the list would get an empty
// search here.
func TestAPIQuerySemicolonIsText(t *testing.T) {
	const want = "王;A"
	for _, q := range []string{url.QueryEscape("王") + ";A", url.QueryEscape(want)} {
		parties := &recordingParties{}
		s := newQueryServer(t, parties, &recordingRooms{})
		if _, rec := s.send(contractRequest{method: "GET", path: "/parties?q=" + q, actor: asStaff}); rec.Code != 200 {
			t.Fatalf("parties q=%s: got %d %s, want 200", q, rec.Code, rec.Body)
		}
		if len(parties.filters) != 1 || parties.filters[0].Query != want {
			t.Errorf("parties q=%s: store got %+v, want query %q", q, parties.filters, want)
		}
		if _, rec := s.send(contractRequest{method: "GET", path: "/users?q=" + q, actor: asAdmin}); rec.Code != 200 {
			t.Fatalf("users q=%s: got %d %s, want 200", q, rec.Code, rec.Body)
		}
		if got := s.users.lastFilter.Query; got != want {
			t.Errorf("users q=%s: store got query %q, want %q", q, got, want)
		}
	}
}

// A query string that cannot be decoded is refused, not read as absent.
func TestAPIQueryUndecodableIsRefused(t *testing.T) {
	for _, path := range []string{
		"/parties?q=%ZZ",
		"/parties?category=%ZZ",
		"/parties?page=%ZZ",
		"/users?status=%ZZ",
	} {
		parties := &recordingParties{}
		s := newQueryServer(t, parties, &recordingRooms{})
		_, rec := s.send(contractRequest{method: "GET", path: path, actor: asAdmin})
		if rec.Code != 422 || decodeProblem(t, rec).Code != "platform.invalid_request" {
			t.Errorf("%s: got %d %s, want 422 platform.invalid_request", path, rec.Code, rec.Body)
		}
		if len(parties.filters) != 0 {
			t.Errorf("%s: the party list ran with %+v", path, parties.filters)
		}
		if s.users.lastFilter != (platformapp.UserFilter{}) {
			t.Errorf("%s: the people list ran with %+v", path, s.users.lastFilter)
		}
	}
}

// Only the parameters an operation declares are refused; an undeclared one
// that cannot be decoded is ignored, and a path outside the contract is
// still not found.
func TestAPIQueryUndecodableUndeclaredIsIgnored(t *testing.T) {
	parties := &recordingParties{}
	s := newQueryServer(t, parties, &recordingRooms{})
	// propertyId is declared for the room list, not the party list.
	for i, path := range []string{"/parties?q=A&unknown=%ZZ", "/parties?q=A&propertyId=%ZZ"} {
		_, rec := s.send(contractRequest{method: "GET", path: path, actor: asStaff})
		if rec.Code != 200 {
			t.Fatalf("%s: got %d %s, want 200", path, rec.Code, rec.Body)
		}
		if len(parties.filters) != i+1 || parties.filters[i].Query != "A" {
			t.Errorf("%s: store got %+v, want query A", path, parties.filters)
		}
	}
	_, rec := s.send(contractRequest{method: "GET", path: "/nowhere?q=%ZZ", actor: asStaff})
	if rec.Code != 404 || decodeProblem(t, rec).Code != "platform.route_not_found" {
		t.Errorf("unknown path: got %d %s, want 404 platform.route_not_found", rec.Code, rec.Body)
	}
}

// The access log names the matched route for a ";" as it does for %3B.
func TestAPIQuerySemicolonKeepsLoggedRoute(t *testing.T) {
	for _, q := range []string{"A;B", "A%3BB"} {
		h := newHarness(t)
		if rec := h.do(http.MethodGet, "/api/v1/parties?q="+q, asStaff); rec.Code != 200 {
			t.Fatalf("q=%s: got %d %s, want 200", q, rec.Code, rec.Body)
		}
		if logs := h.logs.String(); !strings.Contains(logs, `"route":"GET /api/v1/parties"`) {
			t.Errorf("q=%s: logs lack the matched route:\n%s", q, logs)
		}
	}
}

func TestRoomListUndecodablePropertyIDListsNothing(t *testing.T) {
	rooms := &recordingRooms{}
	s := newQueryServer(t, &recordingParties{}, rooms)
	_, rec := s.send(contractRequest{method: "GET", path: "/rooms?propertyId=%ZZ", actor: asStaff})
	if rec.Code != 422 || decodeProblem(t, rec).Code != "platform.invalid_request" {
		t.Errorf("got %d %s, want 422 platform.invalid_request", rec.Code, rec.Body)
	}
	if rooms.calls != 0 {
		t.Errorf("the room list ran %d times, want none", rooms.calls)
	}
}

// Go drops every pair of a query with more pairs than its limit, which
// would list all rooms without propertyId. One pair fewer is read as usual.
func TestRoomListTooManyQueryPairsListsNothing(t *testing.T) {
	for _, tc := range []struct {
		extra, code, calls int
	}{{10000, 422, 0}, {9999, 200, 1}} {
		rooms := &recordingRooms{}
		s := newQueryServer(t, &recordingParties{}, rooms)
		path := "/rooms?propertyId=" + activeID + strings.Repeat("&x=1", tc.extra)
		_, rec := s.send(contractRequest{method: "GET", path: path, actor: asStaff})
		if rec.Code != tc.code || rooms.calls != tc.calls {
			t.Errorf("%d extra pairs: got %d, room list ran %d times, want %d and %d", tc.extra, rec.Code, rooms.calls, tc.code, tc.calls)
		}
		if tc.code == 422 && decodeProblem(t, rec).Code != "platform.invalid_request" {
			t.Errorf("%d extra pairs: got %s, want platform.invalid_request", tc.extra, rec.Body)
		}
	}
}

func TestAPIQueryUndeclaredParametersAreIgnored(t *testing.T) {
	parties := &recordingParties{}
	s := newQueryServer(t, parties, &recordingRooms{})
	_, rec := s.send(contractRequest{method: "GET", path: "/parties?unknown=a;b&q=A", actor: asStaff})
	if rec.Code != 200 {
		t.Fatalf("got %d %s, want 200", rec.Code, rec.Body)
	}
	if len(parties.filters) != 1 || parties.filters[0].Query != "A" {
		t.Errorf("store got %+v, want query A", parties.filters)
	}
}

// Only /api/v1 reads the query string this way; login and the frontend's
// pages answer as they do without one.
func TestQueryHandlingOutsideAPI(t *testing.T) {
	cfg := staticConfig(staticDir(t))
	cfg.Login = &server.LoginConfig{BaseURL: "http://localhost:4200", Provider: googleStub{}, Store: &testSessionStore{}}
	h, err := server.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method, path string
		code         int
	}{
		{http.MethodPost, "/auth/logout", http.StatusSeeOther},
		{http.MethodGet, "/parties", http.StatusOK},
		{http.MethodGet, "/healthz", http.StatusOK},
	} {
		for _, query := range []string{"", "?x=%ZZ", "?q=a;b"} {
			rec := get(h, tc.method, tc.path+query)
			if rec.Code != tc.code || strings.Contains(rec.Header().Get("Content-Type"), "problem") {
				t.Errorf("%s %s%s: got %d %s, want %d", tc.method, tc.path, query, rec.Code, rec.Body, tc.code)
			}
		}
	}
}
