package usecase_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"stds/backend/internal/platform/application/usecase"
	"stds/backend/internal/platform/domain"
)

var fixedNow = time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("UTC+8", 8*3600))

var (
	admin  = usecase.Actor{UserID: "u1", Roles: []usecase.Role{usecase.RoleAdmin}}
	nobody = usecase.Actor{UserID: "u2"} // logged in, holds no role
)

// env is one database with the dependencies built on it.
type env struct {
	db   *memDB
	deps *usecase.Deps
	runs int // executions of the bodies built by writer
	// fail, when set, is returned by the next writer body after its write.
	fail error
}

func newEnv() *env {
	db := newMemDB()
	return &env{db: db, deps: usecase.NewDeps(db, db, db, func() time.Time { return fixedNow })}
}

// receipt is what the writer use case returns.
type receipt struct {
	Row string
	Run int
}

// writer builds the minimal write use case: it inserts its input as a row
// and is audited with the row as target.
func (e *env) writer() usecase.UseCase[string, receipt] {
	return usecase.New(e.deps, usecase.ActionTestWrite,
		usecase.AuditTarget(func(in string, _ receipt) (string, string) { return "row", in }),
		func(ctx context.Context, _ usecase.Call, in string) (receipt, error) {
			e.runs++
			if err := e.db.insert(ctx, in); err != nil {
				return receipt{}, err
			}
			if err := e.fail; err != nil {
				e.fail = nil
				return receipt{}, err
			}
			return receipt{Row: in, Run: e.runs}, nil
		})
}

// ownWriter is writer for an AllActors action, which is not audited.
func (e *env) ownWriter() usecase.UseCase[string, receipt] {
	return usecase.New(e.deps, usecase.ActionTestOwn, usecase.NoAudit[string, receipt](),
		func(ctx context.Context, _ usecase.Call, in string) (receipt, error) {
			e.runs++
			if err := e.db.insert(ctx, in); err != nil {
				return receipt{}, err
			}
			return receipt{Row: in, Run: e.runs}, nil
		})
}

func isCode(err error, code domain.Code) bool {
	errs := domain.AsErrors(err)
	return len(errs) == 1 && errs[0].Code == code
}

// assertNoMisuse fails when anything touched the database without the
// context of an open transaction.
func assertNoMisuse(t *testing.T, db *memDB) {
	t.Helper()
	if m := db.committed().misuse; len(m) != 0 {
		t.Errorf("database used outside its transaction: %v", m)
	}
}

func TestExecuteRejectsActorWithoutPermission(t *testing.T) {
	e := newEnv()
	uc := e.writer()

	_, err := uc.Execute(context.Background(), nobody, "r1")

	if !isCode(err, domain.ErrForbidden) {
		t.Fatalf("err = %v, want %s", err, domain.ErrForbidden.ID())
	}
	if got := e.db.committed(); e.runs != 0 || got.txs != 0 {
		t.Errorf("body runs = %d, transactions = %d; want neither", e.runs, got.txs)
	}
}

// An AllActors action runs for a logged-in actor who holds no role.
func TestExecuteAllowsEveryLoggedInActorWhenActionIsAllActors(t *testing.T) {
	e := newEnv()
	uc := e.ownWriter()

	out, err := uc.Execute(context.Background(), nobody, "r1")

	if err != nil || out != (receipt{Row: "r1", Run: 1}) {
		t.Fatalf("Execute() = %+v, %v; want the first run's receipt", out, err)
	}
	if got := e.db.committed(); !slices.Equal(got.rows, []string{"r1"}) || got.txs != 1 {
		t.Errorf("rows = %v in %d transactions, want [r1] in 1", got.rows, got.txs)
	}
	assertNoMisuse(t, e.db)
}

// An actor without a UserID is not logged in: no use case runs for it,
// whatever the action's row or the roles the actor claims.
func TestExecuteRejectsActorWithoutUserID(t *testing.T) {
	tests := []struct {
		name  string
		build func(*env) usecase.UseCase[string, receipt]
		actor usecase.Actor
	}{
		{"AllActors action", (*env).ownWriter, usecase.Actor{}},
		{"AllActors action, actor claims a role", (*env).ownWriter, usecase.Actor{Roles: admin.Roles}},
		{"action listing the actor's role", (*env).writer, usecase.Actor{Roles: admin.Roles}},
		{"action not listing the actor", (*env).writer, usecase.Actor{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv()
			uc := tt.build(e)

			_, err := uc.Execute(context.Background(), tt.actor, "r1")
			if !isCode(err, domain.ErrUnauthenticated) {
				t.Errorf("Execute: err = %v, want %s", err, domain.ErrUnauthenticated.ID())
			}
			_, err = uc.ExecuteIdempotent(context.Background(), tt.actor, "k1", "r1")
			if !isCode(err, domain.ErrUnauthenticated) {
				t.Errorf("ExecuteIdempotent: err = %v, want %s", err, domain.ErrUnauthenticated.ID())
			}
			if got := e.db.committed(); e.runs != 0 || got.txs != 0 {
				t.Errorf("body runs = %d, transactions = %d; want neither", e.runs, got.txs)
			}
		})
	}
}

func TestExecuteRunsBodyInOneTransactionWithUTCNow(t *testing.T) {
	e := newEnv()
	var got usecase.Call
	visibleInside := -1
	uc := usecase.New(e.deps, usecase.ActionTestRead, usecase.NoAudit[string, int](),
		func(ctx context.Context, c usecase.Call, in string) (int, error) {
			got = c
			if err := e.db.insert(ctx, in); err != nil {
				return 0, err
			}
			visibleInside = len(e.db.committed().rows)
			return len(in), nil
		})

	out, err := uc.Execute(context.Background(), admin, "r1")

	if err != nil || out != 2 {
		t.Fatalf("Execute() = %d, %v; want 2, nil", out, err)
	}
	after := e.db.committed()
	if visibleInside != 0 || !slices.Equal(after.rows, []string{"r1"}) || after.txs != 1 {
		t.Errorf("rows visible before commit = %d, rows after = %v, transactions = %d; want 0, [r1], 1",
			visibleInside, after.rows, after.txs)
	}
	if !got.Now.Equal(fixedNow) || got.Now.Location() != time.UTC {
		t.Errorf("Call.Now = %v, want %v in UTC", got.Now, fixedNow)
	}
	if got.Actor.UserID != "u1" {
		t.Errorf("Call.Actor.UserID = %q, want u1", got.Actor.UserID)
	}
	if len(after.audit) != 0 {
		t.Errorf("NoAudit use case wrote %d audit entries", len(after.audit))
	}
	assertNoMisuse(t, e.db)
}

// The audit entry is written through the transaction's context, so it is
// committed together with the body's writes.
func TestExecuteWritesAuditEntryInTheSameTransaction(t *testing.T) {
	e := newEnv()
	uc := e.writer()

	if _, err := uc.Execute(context.Background(), admin, "r1"); err != nil {
		t.Fatal(err)
	}

	got := e.db.committed()
	want := usecase.AuditEntry{OccurredAt: fixedNow.UTC(), ActorID: "u1", Action: usecase.ActionTestWrite, TargetType: "row", TargetID: "r1"}
	if len(got.audit) != 1 || got.audit[0] != want {
		t.Errorf("audit entries = %+v, want [%+v]", got.audit, want)
	}
	if !slices.Equal(got.rows, []string{"r1"}) || got.txs != 1 {
		t.Errorf("rows = %v in %d transactions, want [r1] in 1", got.rows, got.txs)
	}
	assertNoMisuse(t, e.db)
}

func TestExecuteCommitsNothingWhenBodyFails(t *testing.T) {
	e := newEnv()
	uc := e.writer()
	boom := errors.New("boom")
	e.fail = boom

	out, err := uc.Execute(context.Background(), admin, "r1")

	if !errors.Is(err, boom) || out != (receipt{}) {
		t.Errorf("Execute() = %+v, %v; want zero, boom", out, err)
	}
	if got := e.db.committed(); len(got.rows) != 0 || len(got.audit) != 0 {
		t.Errorf("after a failed body: rows = %v, audit = %+v; want nothing committed", got.rows, got.audit)
	}
}

// A use case whose audit entry cannot be written must not commit its data.
func TestExecuteCommitsNothingWhenAuditFails(t *testing.T) {
	e := newEnv()
	uc := e.writer()
	e.db.auditErr = errors.New("audit down")

	out, err := uc.Execute(context.Background(), admin, "r1")

	if !errors.Is(err, e.db.auditErr) || out != (receipt{}) {
		t.Errorf("Execute() = %+v, %v; want zero and the audit error", out, err)
	}
	if got := e.db.committed(); e.runs != 1 || len(got.rows) != 0 {
		t.Errorf("body runs = %d, committed rows = %v; want the body's write rolled back", e.runs, got.rows)
	}
}

func TestExecuteCommitsNothingWhenBodyPanics(t *testing.T) {
	e := newEnv()
	uc := usecase.New(e.deps, usecase.ActionTestWrite,
		usecase.AuditTarget(func(string, int) (string, string) { return "row", "r1" }),
		func(ctx context.Context, _ usecase.Call, in string) (int, error) {
			_ = e.db.insert(ctx, in)
			panic("body panicked")
		})

	func() {
		defer func() {
			if recover() == nil {
				t.Error("Execute swallowed the panic")
			}
		}()
		_, _ = uc.Execute(context.Background(), admin, "r1")
	}()

	if got := e.db.committed(); len(got.rows) != 0 || len(got.audit) != 0 {
		t.Errorf("after a panic: rows = %v, audit = %+v; want nothing committed", got.rows, got.audit)
	}
}

// A use case built against its action's audit declaration never runs.
func TestExecuteRefusesUseCaseBuiltAgainstItsAuditRule(t *testing.T) {
	target := usecase.AuditTarget(func(int, int) (string, string) { return "row", "1" })
	tests := []struct {
		name   string
		action usecase.Action
		audit  usecase.Audit[int, int]
	}{
		{"audited action built with NoAudit", usecase.ActionTestWrite, usecase.NoAudit[int, int]()},
		{"unaudited action built with AuditTarget", usecase.ActionTestRead, target},
		{"action without an audit rule, NoAudit", usecase.ActionTestNoRule, usecase.NoAudit[int, int]()},
		{"action without an audit rule, AuditTarget", usecase.ActionTestNoRule, target},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv()
			ran := false
			uc := usecase.New(e.deps, tt.action, tt.audit,
				func(context.Context, usecase.Call, int) (int, error) { ran = true; return 1, nil })

			_, err := uc.Execute(context.Background(), admin, 0)

			if err == nil || isCode(err, domain.ErrForbidden) {
				t.Errorf("err = %v, want a refusal that names the audit rule", err)
			}
			if got := e.db.committed(); ran || got.txs != 0 {
				t.Errorf("body ran = %v, transactions = %d; want neither", ran, got.txs)
			}
			if _, err := uc.Execute(context.Background(), nobody, 0); !isCode(err, domain.ErrForbidden) {
				t.Errorf("actor without permission got %v, want forbidden first", err)
			}
		})
	}
}

// The matrix rows that do not say who may perform the action in exactly
// one way. The admin is listed in the first one's Roles.
var malformedRows = []struct {
	name   string
	action usecase.Action
}{
	{"row sets both Roles and AllActors", usecase.ActionTestBothWho},
	{"row sets neither Roles nor AllActors", usecase.ActionTestNoWho},
}

// A use case on a malformed row never runs, for anyone: neither for the
// actor AllActors would let in, nor for the admin the Roles list names.
// The refusal names the action, because the row is at fault, not the actor.
func TestExecuteRefusesUseCaseOnMalformedRow(t *testing.T) {
	for _, row := range malformedRows {
		for _, actor := range []usecase.Actor{nobody, admin} {
			t.Run(row.name+", actor "+actor.UserID, func(t *testing.T) {
				e := newEnv()
				ran := false
				uc := usecase.New(e.deps, row.action, usecase.NoAudit[string, receipt](),
					func(context.Context, usecase.Call, string) (receipt, error) { ran = true; return receipt{}, nil })
				calls := map[string]func() (receipt, error){
					"Execute": func() (receipt, error) { return uc.Execute(context.Background(), actor, "r1") },
					"ExecuteIdempotent": func() (receipt, error) {
						return uc.ExecuteIdempotent(context.Background(), actor, "k1", "r1")
					},
				}
				for name, call := range calls {
					_, err := call()
					if err == nil || len(domain.AsErrors(err)) != 0 || !strings.Contains(err.Error(), string(row.action)) {
						t.Errorf("%s: err = %v, want a refusal that names %s", name, err, row.action)
					}
				}
				if got := e.db.committed(); ran || got.txs != 0 || got.keys != 0 {
					t.Errorf("body ran = %v, transactions = %d, keys = %d; want none", ran, got.txs, got.keys)
				}

				// Not logged in is still the first answer.
				if _, err := uc.Execute(context.Background(), usecase.Actor{Roles: admin.Roles}, "r1"); !isCode(err, domain.ErrUnauthenticated) {
					t.Errorf("actor without a UserID got %v, want %s", err, domain.ErrUnauthenticated.ID())
				}
			})
		}
	}
}

// Positive control for the tests above: memDB refuses and reports a write
// that does not carry an open transaction.
func TestMemDBRejectsUseOutsideATransaction(t *testing.T) {
	db := newMemDB()
	var stale context.Context
	if err := db.InTx(context.Background(), func(ctx context.Context) error { stale = ctx; return nil }); err != nil {
		t.Fatal(err)
	}

	if err := db.insert(context.Background(), "r1"); err == nil {
		t.Error("insert without a transaction succeeded")
	}
	if err := db.Write(stale, usecase.AuditEntry{Action: "a"}); err == nil {
		t.Error("audit write after the transaction ended succeeded")
	}
	if _, err := db.TryLock(context.Background(), "u1", "k1"); err == nil {
		t.Error("idempotency lock without a transaction succeeded")
	}
	if got := db.committed(); len(got.misuse) != 3 || len(got.rows) != 0 || len(got.audit) != 0 {
		t.Errorf("misuse = %v, rows = %v, audit = %v; want three reports and no data", got.misuse, got.rows, got.audit)
	}
}

func TestAllowed(t *testing.T) {
	clerk := []usecase.Role{usecase.RoleTestClerk}
	tests := []struct {
		name   string
		userID string
		roles  []usecase.Role
		action usecase.Action
		want   bool
	}{
		{"listed role", "u", clerk, usecase.ActionTestRead, true},
		{"role listed for another action only", "u", clerk, usecase.ActionTestWrite, false},
		{"one of several roles is listed", "u", []usecase.Role{"stranger", usecase.RoleAdmin}, usecase.ActionTestWrite, true},
		{"role that is in no matrix row", "u", []usecase.Role{"stranger"}, usecase.ActionTestRead, false},
		{"no roles", "u", nil, usecase.ActionTestRead, false},
		{"action that is not in the matrix", "u", []usecase.Role{usecase.RoleAdmin}, "platform.test.missing", false},
		{"exempt action is not a permission", "u", []usecase.Role{usecase.RoleAdmin}, usecase.ActionTestExempt, false},
		{"AllActors action, no roles", "u", nil, usecase.ActionTestOwn, true},
		{"AllActors action, a role listed nowhere", "u", []usecase.Role{"stranger"}, usecase.ActionTestOwn, true},
		{"AllActors action, not logged in", "", nil, usecase.ActionTestOwn, false},
		{"listed role, not logged in", "", clerk, usecase.ActionTestRead, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actor := usecase.Actor{UserID: tt.userID, Roles: tt.roles}
			if got := usecase.Allowed(actor, tt.action); got != tt.want {
				t.Errorf("Allowed(%+v, %s) = %v, want %v", actor, tt.action, got, tt.want)
			}
		})
	}
}

func TestAllowedActions(t *testing.T) {
	// The AllActors rows: the real one and this package's test row.
	open := []usecase.Action{usecase.ActionProfileView, usecase.ActionTestOwn}

	if got := usecase.AllowedActions(usecase.Actor{Roles: admin.Roles}); len(got) != 0 {
		t.Errorf("not logged in: got %v, want none", got)
	}
	if got := usecase.AllowedActions(nobody); !slices.Equal(got, open) {
		t.Errorf("no roles: got %v, want only the AllActors actions %v", got, open)
	}
	got := usecase.AllowedActions(usecase.Actor{UserID: "u3", Roles: []usecase.Role{usecase.RoleTestClerk}})
	if want := append(slices.Clone(open), usecase.ActionTestRead); !slices.Equal(got, want) {
		t.Errorf("clerk: got %v, want %v", got, want)
	}
	if got := usecase.AllowedActions(admin); !slices.Contains(got, usecase.ActionProfileView) || !slices.IsSorted(got) {
		t.Errorf("admin: got %v, want a sorted list that includes %s", got, usecase.ActionProfileView)
	}
}

// A malformed row allows nobody, so no actor is offered its action.
func TestAllowedRefusesMalformedRow(t *testing.T) {
	for _, row := range malformedRows {
		for _, actor := range []usecase.Actor{nobody, admin} {
			if usecase.Allowed(actor, row.action) {
				t.Errorf("%s: Allowed(%+v, %s) = true, want false", row.name, actor, row.action)
			}
			if got := usecase.AllowedActions(actor); slices.Contains(got, row.action) {
				t.Errorf("%s: AllowedActions(%+v) = %v, want it without %s", row.name, actor, got, row.action)
			}
		}
	}
}

// Probe reaches the transaction only for permitted actors and never runs
// the body, through both Execute and ExecuteIdempotent.
func TestProbe(t *testing.T) {
	e := newEnv()
	e.writer()
	descriptors := e.deps.Registered().UseCases
	if len(descriptors) != 1 || descriptors[0].Action != usecase.ActionTestWrite || !descriptors[0].Audited {
		t.Fatalf("registered = %+v, want the audited writer", descriptors)
	}
	d := descriptors[0]
	for name, probe := range map[string]func(context.Context, usecase.Descriptor, usecase.Actor) error{
		"Execute": usecase.Probe, "ExecuteIdempotent": usecase.ProbeIdempotent,
	} {
		if err := probe(context.Background(), d, admin); !errors.Is(err, usecase.ErrProbeReachedTx) {
			t.Errorf("%s: permitted actor got %v, want ErrProbeReachedTx", name, err)
		}
		if err := probe(context.Background(), d, nobody); !isCode(err, domain.ErrForbidden) {
			t.Errorf("%s: actor without permission got %v, want forbidden", name, err)
		}
		if err := probe(context.Background(), d, usecase.Actor{Roles: admin.Roles}); !isCode(err, domain.ErrUnauthenticated) {
			t.Errorf("%s: actor without a UserID got %v, want unauthenticated", name, err)
		}
	}
	if got := e.db.committed(); e.runs != 0 || got.txs != 0 {
		t.Errorf("probing ran the body %d times in %d transactions, want none", e.runs, got.txs)
	}
}

// Each Deps lists only the operations built with it.
func TestRegisteredIsPerDeps(t *testing.T) {
	a, b := newEnv(), newEnv()
	a.writer()
	a.writer()
	b.writer()
	if na, nb := len(a.deps.Registered().UseCases), len(b.deps.Registered().UseCases); na != 2 || nb != 1 {
		t.Errorf("registered use cases = %d and %d, want 2 and 1", na, nb)
	}
}
