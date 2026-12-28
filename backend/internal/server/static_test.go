package server_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	platformapp "stds/backend/internal/platform/application"
	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/server"
)

const (
	indexPage = "<!doctype html><title>STDS</title>"
	appScript = "console.log('app')"
	secret    = "outside the static directory"
)

// staticDir lays out a built frontend in web/ with a file next to it that
// must never be served, and returns web/.
func staticDir(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	web := filepath.Join(base, "web")
	write := func(name, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(web, "index.html"), indexPage)
	write(filepath.Join(web, "main-abc123.js"), appScript)
	write(filepath.Join(web, "media", "logo.svg"), "<svg/>")
	write(filepath.Join(base, "secret.txt"), secret)
	return web
}

func staticConfig(dir string) server.Config {
	return server.Config{
		Facilities: sampleFacilities{},
		Parties:    sampleParties{},
		Properties: sampleProperties{},
		Rooms:      sampleRooms{},
		Leases:     sampleLeases{},

		Logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		Deps:      usecase.NewDeps(passTx{}, nopAudit{}, nil, time.Now),
		Users:     newMemUsers(platformapp.UserRecord{ID: "u1", Email: "u1@estate.tw", Active: true, LoggedIn: true}),
		Ready:     func(context.Context) error { return nil },
		StaticDir: dir,
	}
}

func staticServer(t *testing.T, dir string) http.Handler {
	t.Helper()
	h, err := server.New(staticConfig(dir))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func get(h http.Handler, method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestStaticServesFiles(t *testing.T) {
	h := staticServer(t, staticDir(t))
	tests := []struct{ target, body, contentType string }{
		{"/main-abc123.js", appScript, "text/javascript"},
		{"/media/logo.svg", "<svg/>", "image/svg+xml"},
		{"/", indexPage, "text/html"},
	}
	for _, tt := range tests {
		rec := get(h, http.MethodGet, tt.target)
		if rec.Code != http.StatusOK || rec.Body.String() != tt.body {
			t.Errorf("GET %s = %d %q, want 200 %q", tt.target, rec.Code, rec.Body, tt.body)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, tt.contentType) {
			t.Errorf("GET %s Content-Type = %q, want %s", tt.target, ct, tt.contentType)
		}
	}
	if rec := get(h, http.MethodHead, "/main-abc123.js"); rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Errorf("HEAD /main-abc123.js = %d with %d body bytes, want 200 without a body", rec.Code, rec.Body.Len())
	}
	if rec := get(h, http.MethodPost, "/main-abc123.js"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /main-abc123.js = %d, want 405", rec.Code)
	}
}

// The frontend routes its own addresses: any address that is not a file
// gets index.html. A missing file is still 404, so a stale script reference
// does not get HTML.
func TestStaticFallsBackToIndex(t *testing.T) {
	h := staticServer(t, staticDir(t))
	for _, target := range []string{"/users", "/users/42/edit", "/users/new?q=amy", "/media"} {
		rec := get(h, http.MethodGet, target)
		if rec.Code != http.StatusOK || rec.Body.String() != indexPage {
			t.Errorf("GET %s = %d %q, want 200 with index.html", target, rec.Code, rec.Body)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("GET %s Cache-Control = %q, want no-cache", target, cc)
		}
	}
	for _, target := range []string{"/main-old.js", "/media/missing.png"} {
		if rec := get(h, http.MethodGet, target); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", target, rec.Code)
		}
	}
}

func TestStaticStaysInsideDir(t *testing.T) {
	web := staticDir(t)
	// Links inside the directory that lead out of it.
	if err := os.Symlink(filepath.Join(web, "..", "secret.txt"), filepath.Join(web, "link.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(web, ".."), filepath.Join(web, "up")); err != nil {
		t.Fatal(err)
	}
	h := staticServer(t, web)
	for _, target := range []string{
		"/../secret.txt", "/%2e%2e/secret.txt", "/media/../../secret.txt", "/..%2fsecret.txt",
		"/link.txt", "/up/secret.txt",
	} {
		rec := get(h, http.MethodGet, target)
		if strings.Contains(rec.Body.String(), secret) {
			t.Errorf("GET %s = %d, served a file outside the static directory", target, rec.Code)
		}
	}
}

// The backend's own addresses keep their answers: the API's Problem 404,
// and no index.html for unknown /auth/ addresses or /api/ addresses the
// mux did not recognize as such.
func TestStaticKeepsBackendRoutes(t *testing.T) {
	h := staticServer(t, staticDir(t))
	for _, target := range []string{"/api/v1/nope", "/api/nope"} {
		rec := get(h, http.MethodGet, target)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET %s = %d, want 404", target, rec.Code)
		}
		if p := decodeProblem(t, rec); p.Code != "platform.route_not_found" {
			t.Errorf("GET %s problem code = %q, want platform.route_not_found", target, p.Code)
		}
	}
	// Escaped slashes and letters get past the mux's /api/ routes to the
	// static handler; it must still not answer them with the frontend.
	for _, target := range []string{
		"/auth/nope", "/auth/login", "/auth",
		"/api%2Fnope", "/%61pi%2Fv1%2Fme", "/x%2F..%2Fapi%2Fnope",
	} {
		rec := get(h, http.MethodGet, target)
		if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), indexPage) {
			t.Errorf("GET %s = %d %q, want 404 without index.html", target, rec.Code, rec.Body)
		}
	}
	if rec := get(h, http.MethodGet, "/healthz"); rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Errorf("GET /healthz = %d %q, want 200 from the health check", rec.Code, rec.Body)
	}
	if rec := get(h, http.MethodPost, "/healthz"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /healthz = %d, want 405", rec.Code)
	}
}

func TestStaticDisabledWhenUnset(t *testing.T) {
	h := staticServer(t, "")
	for _, target := range []string{"/", "/users", "/index.html"} {
		if rec := get(h, http.MethodGet, target); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404 without a static directory", target, rec.Code)
		}
	}
}

func TestStaticDirMustHoldTheFrontend(t *testing.T) {
	for name, dir := range map[string]string{
		"missing":       filepath.Join(t.TempDir(), "nope"),
		"no index.html": t.TempDir(),
	} {
		if _, err := server.New(staticConfig(dir)); err == nil {
			t.Errorf("%s: server.New = nil error, want refusal", name)
		}
	}
}
