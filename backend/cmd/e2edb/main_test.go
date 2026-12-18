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
