// Command e2edb recreates the database of the end-to-end tests
// (docs/adr/0017), empty, from the same URL the tests' migrations and
// backend use, so all three reach the same database on the same server.
//
//	e2edb URL         drop and create the database URL names
//	e2edb -check URL  only check URL
//
// It refuses, before connecting, any database whose name does not end in
// "_e2e": the development and test databases must never be dropped here.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// e2eSuffix ends the name of every database this command may drop.
const e2eSuffix = "_e2e"

func main() {
	check := flag.Bool("check", false, "only check that the URL names an end-to-end test database")
	flag.Usage = func() {
		_, _ = fmt.Fprintln(flag.CommandLine.Output(), "usage: e2edb [-check] DATABASE_URL")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*check, flag.Arg(0)); err != nil {
		fmt.Fprintln(os.Stderr, "e2edb:", err)
		os.Exit(1)
	}
}

func run(check bool, url string) error {
	cfg, err := e2eDatabase(url)
	if err != nil {
		return err
	}
	if check {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	return recreate(ctx, cfg)
}

// e2eDatabase parses url as the backend and the migrations do, and
// returns its configuration if it names an end-to-end test database.
// The name is taken from the parsed configuration, so a dbname query
// parameter or a PGDATABASE default cannot slip another database past.
func e2eDatabase(url string) (*pgx.ConnConfig, error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return nil, errors.New("the database URL does not parse") // the message may hold the password
	}
	name := cfg.Database
	if len(name) <= len(e2eSuffix) || !strings.HasSuffix(name, e2eSuffix) {
		return nil, fmt.Errorf("refusing database %q: only a database whose name ends in %q is recreated for end-to-end tests", name, e2eSuffix)
	}
	return cfg, nil
}

// recreate drops the database cfg names and creates it again, empty and
// owned by the connecting user. It connects to the server's maintenance
// database, postgres, with the same host, port, user, and password.
func recreate(ctx context.Context, cfg *pgx.ConnConfig) error {
	name := pgx.Identifier{cfg.Database}.Sanitize()
	admin := cfg.Copy()
	admin.Database = "postgres"
	conn, err := pgx.ConnectConfig(ctx, admin)
	if err != nil {
		return fmt.Errorf("connect to the maintenance database on %s:%d: %w", cfg.Host, cfg.Port, err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	for _, sql := range []string{
		"DROP DATABASE IF EXISTS " + name + " WITH (FORCE)",
		"CREATE DATABASE " + name,
	} {
		if _, err := conn.Exec(ctx, sql); err != nil {
			return fmt.Errorf("%s: %w", sql, err)
		}
	}
	fmt.Printf("e2edb: recreated %s on %s:%d\n", name, cfg.Host, cfg.Port)
	return nil
}
