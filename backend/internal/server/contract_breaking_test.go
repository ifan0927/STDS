package server_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

const sampleContract = `openapi: 3.0.3
info: {title: Sample, version: "1"}
paths:
  /roles: {get: {responses: {"204": {description: ok}}}}
  /old: {get: {deprecated: true, responses: {"204": {description: ok}}}}
  /draft: {get: {x-stability-level: draft, responses: {"204": {description: ok}}}}
  /branch: {post: {requestBody: {content: {application/json: {schema: {allOf: [{type: object}, {type: object, properties: {note: {type: string}}}]}}}}, responses: {"204": {description: ok}}}}
  /users:
    get: {responses: {"200": {description: ok, content: {application/json: {schema: {$ref: "#/components/schemas/User"}}}}}}
    post:
      requestBody: {content: {application/json: {schema: {type: object, properties: {email: {type: string}, name: {type: string}}}}}}
      responses: {"204": {description: ok}}
components:
  schemas:
    User:
      type: object
      required: [id, email]
      properties:
        id: {type: string}
        email: {type: string}
        phone: {type: string}
`

// breakingEdit is one breaking change to sampleContract. The check must print entry,
// which is also the line that acknowledges the change.
type breakingEdit struct {
	name, entry string
	edit        []string // old, new pairs
}

var (
	endpoint      = breakingEdit{"endpoint removed", "GET /roles API path removed without deprecation", []string{"  /roles: {get: {responses: {\"204\": {description: ok}}}}\n", ""}}
	deprecated    = breakingEdit{"deprecated endpoint removed", "GET /old API path removed with deprecation", []string{"  /old: {get: {deprecated: true, responses: {\"204\": {description: ok}}}}\n", ""}}
	draft         = breakingEdit{"draft endpoint removed", "GET /draft API path removed without deprecation", []string{"  /draft: {get: {x-stability-level: draft, responses: {\"204\": {description: ok}}}}\n", ""}}
	requiredField = breakingEdit{"required response field removed", "GET /users removed the required property `email` from the response with the `200` status", []string{"[id, email]", "[id]", "        email: {type: string}\n", ""}}
	optionalField = breakingEdit{"optional response field removed", "GET /users removed the optional property `phone` from the response with the `200` status", []string{"        phone: {type: string}\n", ""}}
	requestField  = breakingEdit{"request field removed", "POST /users removed the request property `name`", []string{", name: {type: string}", ""}}
	newRequired   = breakingEdit{"required request field added", "POST /users added the new required request property `role`", []string{"{type: object, properties: {email:", "{type: object, required: [role], properties: {role: {type: string}, email:"}}
	requestSchema = breakingEdit{"request schema removed", "POST /users removed the schema from the media type `application/json` of the request body", []string{"{schema: {type: object, properties: {email: {type: string}, name: {type: string}}}}", "{}"}}
	requestBranch = breakingEdit{"request allOf branch removed", "POST /branch removed `subschema #2` from the request body `allOf` list", []string{", {type: object, properties: {note: {type: string}}}", ""}}
	breakingEdits = []breakingEdit{endpoint, deprecated, draft, requiredField, optionalField, requestField, newRequired, requestSchema, requestBranch}

	newEndpoint = []string{"paths:\n", "paths:\n  /reports: {get: {responses: {\"204\": {description: ok}}}}\n"}
	newField    = []string{"        phone:", "        nickname: {type: string}\n        phone:"}
)

func edited(t *testing.T, edits ...[]string) string {
	t.Helper()
	contract := sampleContract
	for _, pair := range slices.Collect(slices.Chunk(slices.Concat(edits...), 2)) {
		if !strings.Contains(contract, pair[0]) {
			t.Fatalf("the sample contract does not contain %q", pair[0])
		}
		contract = strings.Replace(contract, pair[0], pair[1], 1)
	}
	// An invalid document must never count as a breaking change.
	spec, err := openapi3.NewLoader().LoadFromData([]byte(contract))
	if err != nil {
		t.Fatal(err)
	}
	if err := spec.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}
	return contract
}

// contractRepo is a temporary Git repository with a contract and its list of
// acknowledged changes. Unless plantToolConfig is used it holds nothing else:
// the script that CI runs must find the tool and its settings from its own
// location.
type contractRepo struct {
	t    *testing.T
	dir  string
	root string // the checkout whose script runs
}

func newContractRepo(t *testing.T) contractRepo {
	t.Parallel()
	r := contractRepo{t, t.TempDir(), "../../.."}
	r.git("init", "-q", "-b", "pr")
	return r
}

func (r contractRepo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.CommandContext(r.t.Context(), "git", args...)
	cmd.Dir = r.dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r contractRepo) commit(contract string, acknowledged ...string) string {
	r.t.Helper()
	if err := os.MkdirAll(filepath.Join(r.dir, "api"), 0o755); err != nil {
		r.t.Fatal(err)
	}
	for name, content := range map[string]string{
		"openapi.yaml":                      contract,
		"acknowledged-breaking-changes.txt": strings.Join(append(acknowledged, ""), "\n"),
	} {
		if err := os.WriteFile(filepath.Join(r.dir, "api", name), []byte(content), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", "sample")
	return r.git("rev-parse", "HEAD")
}

// plantToolConfig adds settings that hide /roles from oasdiff, which reads
// .oasdiff.yaml from its working directory. In CI that directory can belong to
// the pull request, so the script runs from a copy of the files it needs:
// planting in the real checkout would affect other tests.
func (r *contractRepo) plantToolConfig() {
	r.t.Helper()
	for _, pattern := range []string{"scripts/ci/*", "api/*", "backend/go.mod", "backend/go.sum"} {
		files, err := filepath.Glob(filepath.Join(r.root, pattern))
		if err != nil {
			r.t.Fatal(err)
		}
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				r.t.Fatal(err)
			}
			dir := filepath.Join(r.dir, filepath.Dir(pattern))
			if err := errors.Join(os.MkdirAll(dir, 0o755), os.WriteFile(filepath.Join(dir, filepath.Base(file)), data, 0o755)); err != nil {
				r.t.Fatal(err)
			}
		}
	}
	for _, dir := range []string{".", "api", "backend", "scripts/ci"} {
		if err := os.WriteFile(filepath.Join(r.dir, dir, ".oasdiff.yaml"), []byte("unmatch-path: /roles\n"), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	r.root = r.dir
}

// check runs the script and returns its output and exit code.
func (r contractRepo) check(base string, env ...string) (string, int) {
	r.t.Helper()
	script, err := filepath.Abs(filepath.Join(r.root, "scripts/ci/contract-breaking.sh"))
	if err != nil {
		r.t.Fatal(err)
	}
	cmd := exec.CommandContext(r.t.Context(), script, base)
	cmd.Dir = r.dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		r.t.Fatalf("the check did not run: %v", err)
	}
	return string(out), cmd.ProcessState.ExitCode()
}

func TestContractBreaking(t *testing.T) {
	type testCase struct {
		name         string
		edits        [][]string
		acknowledged []string
		baseMoved    bool           // the base branch gains an endpoint the PR branch lacks
		toolConfig   bool           // the pull request adds settings for oasdiff
		want         []breakingEdit // the changes the check must name; none means it passes
	}
	cases := []testCase{
		{name: "unchanged"},
		{name: "new endpoint", edits: [][]string{newEndpoint}},
		{name: "new optional field", edits: [][]string{newField}},
		{name: "two endpoints, one listed", edits: [][]string{endpoint.edit, optionalField.edit}, acknowledged: []string{endpoint.entry}, want: []breakingEdit{optionalField}},
		{name: "two fields of one response, one listed", edits: [][]string{requiredField.edit, optionalField.edit}, acknowledged: []string{requiredField.entry}, want: []breakingEdit{optionalField}},
		{name: "lines that only resemble an entry", edits: [][]string{endpoint.edit}, acknowledged: []string{"", strings.ToUpper(endpoint.entry), "note: " + endpoint.entry, endpoint.entry + " ", endpoint.entry + "\r"}, want: []breakingEdit{endpoint}},
		{name: "base moved on", baseMoved: true},
		{name: "base moved on, field removed", baseMoved: true, edits: [][]string{optionalField.edit}, want: []breakingEdit{optionalField}},
	}
	cases = append(cases, testCase{name: "endpoint removed, oasdiff settings added", toolConfig: true, edits: [][]string{endpoint.edit}, want: []breakingEdit{endpoint}})
	for _, r := range breakingEdits {
		cases = append(cases,
			testCase{name: r.name + ", not listed", edits: [][]string{r.edit}, want: []breakingEdit{r}},
			testCase{name: r.name + ", listed", edits: [][]string{r.edit}, acknowledged: []string{r.entry}})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newContractRepo(t)
			base := repo.commit(edited(t))
			if tc.baseMoved {
				repo.git("switch", "-q", "-c", "base")
				base = repo.commit(edited(t, newEndpoint))
				repo.git("switch", "-q", "pr")
			}
			if tc.toolConfig {
				repo.plantToolConfig()
			}
			repo.commit(edited(t, tc.edits...), tc.acknowledged...)

			out, code := repo.check(base)
			passed := strings.Contains(out, "contract-breaking: ok")
			if len(tc.want) == 0 {
				if code != 0 || !passed {
					t.Fatalf("expected a pass, got exit %d:\n%s", code, out)
				}
				return
			}
			if code != 1 || passed || !strings.Contains(out, "::error::") || strings.Contains(out, "/reports") {
				t.Errorf("expected exit 1 and an error about the pull request's own changes, got exit %d:\n%s", code, out)
			}
			for _, r := range breakingEdits {
				want := slices.ContainsFunc(tc.want, func(w breakingEdit) bool { return w.entry == r.entry })
				if strings.Contains(out, r.entry) != want {
					t.Errorf("names %q: want %t, got:\n%s", r.entry, want, out)
				}
			}
		})
	}
}

// A comparison that did not happen must fail with its own message: it is
// neither a pass nor a breaking change.
func TestContractBreakingCannotCompare(t *testing.T) {
	const toolMessage = "sample tool failure"
	for _, tc := range []struct {
		name, base, head string
		brokenTool       bool
		passes           string // the subcommand that the broken tool still runs
	}{
		{name: "contract is not YAML", base: edited(t), head: "paths: [\n"},
		// oasdiff itself accepts these two as a base without endpoints.
		{name: "base contract is empty", base: "", head: edited(t)},
		{name: "base contract is not OpenAPI", base: "hello: world\n", head: edited(t)},
		{name: "tool fails", base: edited(t), head: edited(t, newField), brokenTool: true},
		{name: "tool fails after validation", base: edited(t), head: edited(t, newField), brokenTool: true, passes: "validate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := newContractRepo(t)
			base := repo.commit(tc.base)
			repo.commit(tc.head)
			var env []string
			if tc.brokenTool {
				bin := t.TempDir()
				// Exit 1 is also what oasdiff returns for a breaking change.
				stub := "#!/bin/sh\necho '" + toolMessage + "' >&2\nexit 1\n"
				stub = strings.Replace(stub, "\n", "\n[ \"$3\" = '"+tc.passes+"' ] && exit 0\n", 1) // go tool oasdiff <subcommand>
				if err := os.WriteFile(filepath.Join(bin, "go"), []byte(stub), 0o755); err != nil {
					t.Fatal(err)
				}
				env = append(env, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			}

			out, code := repo.check(base, env...)
			if code == 0 || !strings.Contains(out, "::error::Could not compare the contracts") || strings.Contains(out, "contract-breaking: ok") ||
				tc.brokenTool && !strings.Contains(out, toolMessage) {
				t.Fatalf("expected a failed comparison, got exit %d:\n%s", code, out)
			}
		})
	}
}

// The first push of a branch has no base commit; migrations-immutable.sh skips too.
func TestContractBreakingWithoutBase(t *testing.T) {
	for name, base := range map[string]string{
		"zero":    strings.Repeat("0", 40),
		"unknown": strings.Repeat("1", 40),
	} {
		t.Run(name, func(t *testing.T) {
			repo := newContractRepo(t)
			repo.commit(edited(t))
			repo.commit(edited(t, endpoint.edit))

			out, code := repo.check(base)
			if want := "contract-breaking: no usable base commit (" + base + "), skipping"; code != 0 || !strings.Contains(out, want) {
				t.Fatalf("expected exit 0 and %q, got exit %d:\n%s", want, code, out)
			}
		})
	}
}
