package main

import (
	"strings"
	"testing"
)

// Only a database named *_e2e is ever recreated, whatever form the URL
// takes, and the refusal comes before any connection.
func TestE2EDatabaseRefusesOtherDatabases(t *testing.T) {
	refused := []string{
		"postgres://stds:stds@localhost:55432/stds?sslmode=disable",
		"postgres://stds:stds@localhost:55432/stds_test?sslmode=disable",
		"postgres://stds:stds@localhost:55432/stds_e2e?sslmode=disable&dbname=stds",
		"postgres://stds:stds@localhost:55432/stds_e2e_old?sslmode=disable",
		"postgres://stds:stds@localhost:55432/_e2e?sslmode=disable",
		"host=localhost port=55432 user=stds dbname=stds",
		"postgres://stds:stds@localhost:55432/?sslmode=disable",
	}
	for _, url := range refused {
		if _, err := e2eDatabase(url); err == nil || !strings.Contains(err.Error(), "refusing") {
			t.Errorf("e2eDatabase(%q) error = %v, want a refusal", url, err)
		}
	}
	if _, err := e2eDatabase("postgres://stds:secret-pw@[bad"); err == nil || strings.Contains(err.Error(), "secret-pw") {
		t.Errorf("e2eDatabase(unparsable) error = %v, want an error without the password", err)
	}
}

func TestE2EDatabaseAcceptsTheE2EDatabase(t *testing.T) {
	for url, want := range map[string]string{
		"postgres://stds:stds@localhost:55432/stds_e2e?sslmode=disable": "stds_e2e",
		"postgres://stds:stds@localhost:5432/stds_e2e?sslmode=disable":  "stds_e2e",
		"host=localhost port=5432 user=stds dbname=stds_e2e":            "stds_e2e",
	} {
		cfg, err := e2eDatabase(url)
		if err != nil || cfg.Database != want {
			t.Errorf("e2eDatabase(%q) = %v, %v; want database %s", url, cfg, err, want)
		}
	}
}

// PostgreSQL cuts identifiers to 63 bytes, so a longer name ending in
// _e2e would name, and drop, the database its first 63 bytes name.
func TestE2EDatabaseRefusesNamesPostgreSQLWouldCut(t *testing.T) {
	accepted := []string{
		strings.Repeat("a", 59) + "_e2e",       // 63 bytes
		"a" + strings.Repeat("é", 29) + "_e2e", // 63 bytes, 34 characters
	}
	for _, name := range accepted {
		cfg, err := e2eDatabase("host=localhost port=5432 user=stds dbname=" + name)
		if err != nil || cfg.Database != name {
			t.Errorf("e2eDatabase(dbname=%q) = %v, %v; want it accepted", name, cfg, err)
		}
	}
	refused := []string{
		strings.Repeat("a", 60) + "_e2e",          // 64 bytes
		"stds" + strings.Repeat("x", 59) + "_e2e", // 67 bytes; the first 63 name another database
		"aa" + strings.Repeat("é", 29) + "_e2e",   // 64 bytes, 35 characters
		strings.Repeat("é", 30) + "_e2e",          // 64 bytes, 34 characters
		strings.Repeat("數", 20) + "_e2e",          // 64 bytes, 24 characters
	}
	for _, name := range refused {
		if _, err := e2eDatabase("host=localhost port=5432 user=stds dbname=" + name); err == nil || !strings.Contains(err.Error(), "refusing") {
			t.Errorf("e2eDatabase(dbname of %d bytes) error = %v, want a refusal", len(name), err)
		}
	}
	if _, err := e2eDatabase("postgres://stds:stds@localhost:5432/stds" + strings.Repeat("x", 59) + "_e2e?sslmode=disable"); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Errorf("e2eDatabase(URL naming 67 bytes) error = %v, want a refusal", err)
	}
}

func TestE2EDatabaseRefusesNUL(t *testing.T) {
	if err := checkName("stds\x00_e2e"); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Errorf("checkName(name with NUL) error = %v, want a refusal", err)
	}
	for _, url := range []string{
		"postgres://stds:stds@localhost:5432/stds%00_e2e?sslmode=disable",
		"host=localhost port=5432 user=stds dbname='stds\x00_e2e'",
	} {
		if _, err := e2eDatabase(url); err == nil {
			t.Errorf("e2eDatabase(%q) = nil error, want it refused", url)
		}
	}
}

// The e2e database must be on one server: with fallback hosts, this
// command and the migrations or the backend could reach different ones.
func TestE2EDatabaseRefusesMoreThanOneServer(t *testing.T) {
	refused := []string{
		"postgres://u:p@h1:5432,h2:5432/stds_e2e",
		"postgres://u:p@h1:5432,h2:5432/stds_e2e?sslmode=disable&target_session_attrs=read-write",
		"postgres://u:p@h1:5432,h1:5433/stds_e2e?sslmode=disable",
		"host=h1,h2 port=5432 user=u dbname=stds_e2e sslmode=disable",
		"host=h1,h2 port=5432,5433 user=u dbname=stds_e2e",
	}
	for _, url := range refused {
		_, err := e2eDatabase(url)
		if err == nil || !strings.Contains(err.Error(), "more than one server") {
			t.Errorf("e2eDatabase(%q) error = %v, want a refusal naming more than one server", url, err)
		}
	}
	// sslmode=prefer (the default) adds a fallback to the same server
	// without TLS; that is still one server.
	for _, url := range []string{
		"postgres://u:p@h1:5432/stds_e2e",
		"postgres://u:p@h1:5432/stds_e2e?sslmode=prefer",
		"host=h1 port=5432 user=u dbname=stds_e2e",
	} {
		if _, err := e2eDatabase(url); err != nil {
			t.Errorf("e2eDatabase(%q) = %v, want it accepted", url, err)
		}
	}
}

// -check never connects: it succeeds for the e2e database even with no
// server listening, and refuses the others.
func TestRunCheckDoesNotConnect(t *testing.T) {
	if err := run(true, "postgres://stds:stds@127.0.0.1:1/stds_e2e?sslmode=disable"); err != nil {
		t.Errorf("run(check, e2e) = %v, want nil without a server", err)
	}
	if err := run(true, "postgres://stds:stds@127.0.0.1:1/stds?sslmode=disable"); err == nil {
		t.Error("run(check, stds) = nil, want a refusal")
	}
}
