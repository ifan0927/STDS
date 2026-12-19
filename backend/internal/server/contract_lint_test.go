package server_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"go.yaml.in/yaml/v4"
)

// An inline ignore can suppress every vacuum rule, including one banning ignores.
func TestContractHasNoLintIgnores(t *testing.T) {
	data, err := os.ReadFile(contractFile)
	if err != nil {
		t.Fatal(err)
	}
	var root yaml.Node
	if err := yaml.Load(data, &root); err != nil {
		t.Fatal(err)
	}
	var visit func(*yaml.Node)
	visit = func(n *yaml.Node) {
		for i, child := range n.Content {
			if n.Kind == yaml.MappingNode && i%2 == 0 && child.Value == "x-lint-ignore" {
				t.Errorf("%s:%d: x-lint-ignore is forbidden, put exemptions in api/vacuum.yaml", contractFile, child.Line)
			}
			visit(child)
		}
	}
	visit(&root)
}

func TestContractLint(t *testing.T) {
	const rules = "../../../api/vacuum.yaml"
	const samples = "testdata/contract/"
	for _, tc := range []struct {
		name, file, rule, path, method string
	}{
		{"missing", samples + "missing.yaml", "stds-default-problem", "/users", "get"},
		{"inline", samples + "inline.yaml", "stds-default-problem", "/users", "post"},
		{"other", samples + "other.yaml", "stds-default-problem", "/me", "put"},
		{"patch", samples + "patch.yaml", "stds-no-patch", "/me", "patch"},
		{"valid", samples + "valid.yaml", "", "", ""},
		{"contract", contractFile, "", "", ""},
		{"404", samples + "404.yaml", "stds-error-problem", "/users", "get"},
		{"503", samples + "503.yaml", "stds-error-problem", "/users", "post"},
		{"4XX", samples + "4XX.yaml", "stds-error-problem", "/me", "put"},
		{"5XX", samples + "5XX.yaml", "stds-error-problem", "/me", "get"},
		{"explicit", samples + "explicit.yaml", "", "", ""},
		{"multiple", samples + "multiple.yaml", "", "", ""},
		{"paged", samples + "paged.yaml", "", "", ""},
		{"unsorted", samples + "unsorted.yaml", "", "", ""},
		{"roles", samples + "roles.yaml", "", "", ""},
		{"missing-page", samples + "missing-page.yaml", "stds-list-shape", `["components","schemas","ProjectList","properties"]`, ""},
		{"missing-page-size", samples + "missing-page-size.yaml", "stds-list-shape", `["components","schemas","ProjectList","properties"]`, ""},
		{"missing-total", samples + "missing-total.yaml", "stds-list-shape", `["paths","/projects","get","responses","200","content","application/json","schema","properties"]`, ""},
		{"unpaged", samples + "unpaged.yaml", "stds-list-shape", `["components","schemas","RoleListCopy","properties"]`, ""},
		{"no-page-ref", samples + "no-page-ref.yaml", "stds-list-params", `["paths","/projects","get"]`, ""},
		{"no-page-size-ref", samples + "no-page-size-ref.yaml", "stds-list-params", `["paths","/projects","get"]`, ""},
		{"inline-page", samples + "inline-page.yaml", "stds-list-params", `["paths","/projects","get"]`, ""},
		{"no-params", samples + "no-params.yaml", "stds-list-params", `["paths","/projects","post"]`, ""},
		{"sort-no-enum", samples + "sort-no-enum.yaml", "stds-sort-enum", `["paths","/reports","get","parameters",1]`, ""},
		{"sort-no-default", samples + "sort-no-default.yaml", "stds-sort-enum", `["paths","/reports","parameters",0]`, ""},
		{"project-page", samples + "project-page.yaml", "stds-list-params", `["paths","/projects","post"]`, ""},
		{"optional-total", samples + "optional-total.yaml", "stds-list-shape", `["components","schemas","ProjectList","properties"]`, ""},
		{"lists", samples + "lists.yaml", "", "", ""},
		{"sort-null", samples + "sort-null.yaml", "stds-sort-enum", `["paths","/reports","get","parameters",0]`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// An invalid document must never count as a rule violation.
			spec, err := openapi3.NewLoader().LoadFromFile(tc.file)
			if err != nil {
				t.Fatal(err)
			}
			if err := spec.Validate(t.Context()); err != nil {
				t.Fatal(err)
			}

			cmd := exec.CommandContext(t.Context(), "go", "tool", "vacuum", "lint",
				"--no-update-check", "-r", rules, "--format", "json", tc.file)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			// With no method, compare the entire JSON path, including numeric parameter indexes.
			if tc.rule != "" && tc.method == "" {
				var got []struct {
					Code string
					Path json.RawMessage
				}
				var path bytes.Buffer
				if decodeErr := json.Unmarshal(out, &got); decodeErr != nil || cmd.ProcessState.ExitCode() != 1 ||
					len(got) != 1 || got[0].Code != tc.rule || json.Compact(&path, got[0].Path) != nil || path.String() != tc.path {
					t.Fatalf("expected exit 1 and only %s at %s, got %s (%v, %v): %s", tc.rule, tc.path, out, err, decodeErr, &stderr)
				}
				return
			}
			var findings []struct {
				Code string
				Path []string
			}
			if decodeErr := json.Unmarshal(out, &findings); decodeErr != nil || findings == nil {
				t.Fatalf("expected vacuum JSON array, got %q (%v, %v): %s", out, decodeErr, err, &stderr)
			}
			if tc.name == "multiple" || tc.name == "lists" {
				want := []string{
					"stds-default-problem paths./projects.delete",
					"stds-error-problem paths./projects.delete.responses.400",
					"stds-error-problem paths./projects.delete.responses.5xx",
					"stds-no-patch paths./projects.patch",
				}
				if tc.name == "lists" {
					want = []string{
						"stds-list-params paths./projects.post", "stds-list-shape components.schemas.RoleList.properties", "stds-list-shape paths./projects.post.responses.201.content.application/json.schema.properties", "stds-list-shape paths./projects.post.responses.202.content.application/json.schema.properties", "stds-list-shape paths./projects.post.responses.203.content.application/json.schema.properties", "stds-list-shape paths./projects.post.responses.206.content.application/json.schema.properties",
						"stds-list-shape paths./roles.get.responses.201.content.application/json.schema.properties",
						"stds-list-shape paths./roles.get.responses.202.content.application/json.schema.properties",
						"stds-list-shape paths./roles.get.responses.203.content.application/json.schema.properties",
					}
				}
				var got []string
				for _, f := range findings {
					got = append(got, f.Code+" "+strings.Join(f.Path, "."))
				}
				slices.Sort(got)
				if cmd.ProcessState.ExitCode() != 1 || !slices.Equal(got, want) {
					t.Fatalf("expected exit 1 and %v, got %v (%v): %s", want, got, err, &stderr)
				}
				return
			}
			if tc.rule == "" {
				if err != nil || len(findings) != 0 {
					t.Fatalf("expected clean lint, got %s (%v): %s", out, err, &stderr)
				}
				return
			}

			want := []string{"paths", tc.path, tc.method}
			if tc.rule == "stds-error-problem" {
				// Explicit error cases are named after the response key.
				want = append(want, "responses", tc.name)
			}
			if cmd.ProcessState.ExitCode() != 1 || len(findings) != 1 || findings[0].Code != tc.rule ||
				len(findings[0].Path) < len(want) || !slices.Equal(findings[0].Path[:len(want)], want) {
				t.Fatalf("expected exit 1 and only %s at %v, got %s (%v): %s", tc.rule, want, out, err, &stderr)
			}
		})
	}
}
