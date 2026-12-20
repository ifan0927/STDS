// Command schemadoc writes the table descriptions and the ER diagram of a
// migrated database (docs/adr/0023).
//
//	schemadoc DATABASE_URL DIR
//
// It only reads the database. It writes nothing when a table or column has
// no comment, and names every one that is missing.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: schemadoc DATABASE_URL DIR")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "schemadoc:", err)
		os.Exit(1)
	}
}

func run(url, dir string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	tables, err := load(ctx, url)
	if err != nil {
		return err
	}
	if len(tables) == 0 {
		return errors.New("the database has no tables; run the migrations first")
	}
	if missing := missingComments(tables); len(missing) != 0 {
		return fmt.Errorf("add COMMENT ON in the migration for:\n  %s", strings.Join(missing, "\n  "))
	}
	for file, content := range map[string]string{
		"tables.md":     tablesDocument(tables),
		"er-diagram.md": erDocument(tables),
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// table is one table as schema.sql (the query) describes it.
type table struct {
	Name, Comment string
	Columns       []column
	Constraints   []constraint
	Indexes       []string   // definitions, without the ones a constraint owns
	UniqueKeys    [][]string // columns of every unique index that covers all rows
}

type column struct {
	Name, Type, Default, Comment string
	Nullable                     bool
}

type constraint struct {
	Name, Type, Definition string // Type is pg_constraint.contype
	Columns                []string
	References             string // the table a foreign key points to
}

//go:embed schema.sql
var schemaQuery string

func load(ctx context.Context, url string) ([]table, error) {
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close(context.Background()) }()
	var raw []byte
	if err := conn.QueryRow(ctx, schemaQuery).Scan(&raw); err != nil {
		return nil, fmt.Errorf("read the system catalog: %w", err)
	}
	var tables []table
	return tables, json.Unmarshal(raw, &tables)
}
