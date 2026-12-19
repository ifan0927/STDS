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

// removal is one breaking edit of sampleContract. The check must print entry,
// which is also the line that acknowledges the change.
type removal struct {
	name, entry string
	edit        []string // old, new pairs
}

var (
	endpoint      = removal{"endpoint", "GET /roles API path removed without deprecation", []string{"  /roles: {get: {responses: {\"204\": {description: ok}}}}\n", ""}}
	deprecated    = removal{"deprecated endpoint", "GET /old API path removed with deprecation", []string{"  /old: {get: {deprecated: true, responses: {\"204\": {description: ok}}}}\n", ""}}
	draft         = removal{"draft endpoint", "GET /draft API path removed without deprecation", []string{"  /draft: {get: {x-stability-level: draft, responses: {\"204\": {description: ok}}}}\n", ""}}
	requiredField = removal{"required response field", "GET /users removed the required property `email` from the response with the `200` status", []string{"[id, email]", "[id]", "        email: {type: string}\n", ""}}
	optionalField = removal{"optional response field", "GET /users removed the optional property `phone` from the response with the `200` status", []string{"        phone: {type: string}\n", ""}}
	requestField  = removal{"request field", "POST /users removed the request property `name`", []string{", name: {type: string}", ""}}
	removals      = []removal{endpoint, deprecated, draft, requiredField, optionalField, requestField}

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
// acknowledged changes. It holds nothing else: the script that CI runs must
// find the tool and its settings from its own location.
type contractRepo struct {
	t   *testing.T
	dir string
}

func newContractRepo(t *testing.T) contractRepo {
	t.Parallel()
	r := contractRepo{t, t.TempDir()}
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

// check runs the script and returns its output and exit code.
func (r contractRepo) check(base string, env ...string) (string, int) {
	r.t.Helper()
	script, err := filepath.Abs("../../../scripts/ci/contract-breaking.sh")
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
		baseMoved    bool      // the base branch gains an endpoint the PR branch lacks
		want         []removal // the changes the check must name; none means it passes
	}
	cases := []testCase{
		{name: "unchanged"},
		{name: "new endpoint", edits: [][]string{newEndpoint}},
		{name: "new optional field", edits: [][]string{newField}},
		{name: "two endpoints, one listed", edits: [][]string{endpoint.edit, optionalField.edit}, acknowledged: []string{endpoint.entry}, want: []removal{optionalField}},
		{name: "two fields of one response, one listed", edits: [][]string{requiredField.edit, optionalField.edit}, acknowledged: []string{requiredField.entry}, want: []removal{optionalField}},
		{name: "base moved on", baseMoved: true},
		{name: "base moved on, field removed", baseMoved: true, edits: [][]string{optionalField.edit}, want: []removal{optionalField}},
	}
	for _, r := range removals {
		cases = append(cases,
			testCase{name: r.name + " removed, not listed", edits: [][]string{r.edit}, want: []removal{r}},
			testCase{name: r.name + " removed, listed", edits: [][]string{r.edit}, acknowledged: []string{r.entry}})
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
			for _, r := range removals {
				want := slices.ContainsFunc(tc.want, func(w removal) bool { return w.entry == r.entry })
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
	}{
		{name: "contract is not YAML", base: edited(t), head: "paths: [\n"},
		// oasdiff itself accepts these two as a base without endpoints.
		{name: "base contract is empty", base: "", head: edited(t)},
		{name: "base contract is not OpenAPI", base: "hello: world\n", head: edited(t)},
		{name: "tool fails", base: edited(t), head: edited(t, newField), brokenTool: true},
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
