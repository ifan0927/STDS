// Package usecase is the only way application code runs an operation.
//
// Every use case is built with New and invoked with Execute or
// ExecuteIdempotent, which always:
//  1. check that the actor is logged in and permitted to perform the use
//     case's Action,
//  2. run the use case inside one transaction,
//  3. write an audit entry in the same transaction when the action is audited.
//
// Use case bodies only load data, call domain functions, and save results.
//
// Operations that have no logged-in actor (logging in, checking a session,
// the bootstrap admin grant) are exempt operations, built with NewExempt.
// They skip step 1 and nothing else, and only the operations listed in
// permissions.go may be built that way.
//
// Only this package starts transactions and writes audit entries: Deps
// keeps both to itself.
package usecase

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"stds/backend/internal/platform/domain"
)

// Actor is the authenticated person performing a use case. An Actor with
// an empty UserID is not logged in, and every use case refuses it.
type Actor struct {
	UserID string
	Roles  []Role
}

// Call is what an operation body receives besides its input.
type Call struct {
	// Actor is the person performing a use case. In exempt operations it
	// has no roles, and UserID is "system:<source>" or empty.
	Actor Actor
	Now   time.Time // pass to domain functions; domain code never reads the clock
}

// TxRunner runs fn in one database transaction. Repositories pick the
// transaction up from the context passed to fn.
type TxRunner interface {
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// AuditEntry records one audited execution.
type AuditEntry struct {
	OccurredAt time.Time
	ActorID    string
	Action     Action
	TargetType string
	TargetID   string
}

// AuditWriter stores audit entries. It must use the transaction in ctx.
type AuditWriter interface {
	Write(ctx context.Context, e AuditEntry) error
}

// Deps are the shared dependencies of every operation. Only the composition
// root builds them, with NewDeps. The fields are unexported so that
// application code cannot start a transaction or write an audit entry
// except by running an operation.
type Deps struct {
	tx          TxRunner
	audit       AuditWriter
	idempotency IdempotencyStore
	clock       func() time.Time

	useCases []Descriptor
	exempt   []ExemptDescriptor
}

// NewDeps returns the dependencies operations are built with. idempotency
// may be nil when no use case is executed with an idempotency key.
func NewDeps(tx TxRunner, audit AuditWriter, idempotency IdempotencyStore, clock func() time.Time) *Deps {
	return &Deps{tx: tx, audit: audit, idempotency: idempotency, clock: clock}
}

// Registry describes the operations built with one Deps.
type Registry struct {
	UseCases []Descriptor
	Exempt   []ExemptDescriptor
}

// Registered describes every operation built with d so far.
func (d *Deps) Registered() Registry {
	return Registry{UseCases: slices.Clone(d.useCases), Exempt: slices.Clone(d.exempt)}
}

// Audit decides whether and how an operation is audited. Every operation
// must choose explicitly with NoAudit or AuditTarget, and the choice must
// match the AuditRule declared for its action.
type Audit[In, Out any] struct {
	target func(In, Out) (targetType, targetID string)
}

// NoAudit marks an operation whose action is declared NotAudited.
func NoAudit[In, Out any]() Audit[In, Out] { return Audit[In, Out]{} }

// AuditTarget marks an audited operation; fn names the affected record.
func AuditTarget[In, Out any](fn func(In, Out) (targetType, targetID string)) Audit[In, Out] {
	return Audit[In, Out]{target: fn}
}

// checkWho refuses a matrix row that does not say who may perform the
// action in exactly one way.
func checkWho(action Action, p Permission) error {
	if !p.saysWhoOnce() {
		return fmt.Errorf("usecase: %s must set exactly one of Roles and AllActors, got Roles=%v AllActors=%v",
			action, p.Roles, p.AllActors)
	}
	return nil
}

// checkAudit compares how an operation was built with the rule declared for
// its action.
func checkAudit(action Action, rule AuditRule, audited bool) error {
	switch {
	case rule == Audited && !audited:
		return fmt.Errorf("usecase: %s is declared audited but was built with NoAudit", action)
	case rule == NotAudited && audited:
		return fmt.Errorf("usecase: %s is declared not audited but was built with AuditTarget", action)
	case rule != Audited && rule != NotAudited:
		return fmt.Errorf("usecase: %s does not declare whether it is audited", action)
	}
	return nil
}

// write stores the audit entry of a successful execution, if the operation
// is audited. ctx must be the transaction's context.
func (a Audit[In, Out]) write(ctx context.Context, w AuditWriter, call Call, action Action, in In, out Out) error {
	if a.target == nil {
		return nil
	}
	targetType, targetID := a.target(in, out)
	return w.Write(ctx, AuditEntry{
		OccurredAt: call.Now,
		ActorID:    call.Actor.UserID,
		Action:     action,
		TargetType: targetType,
		TargetID:   targetID,
	})
}

// UseCase is a permission-checked, transactional, optionally audited
// operation. It runs only for a logged-in actor (platform.unauthenticated
// otherwise) whom the matrix allows (platform.forbidden otherwise).
type UseCase[In, Out any] struct {
	deps    *Deps
	action  Action
	audit   Audit[In, Out]
	run     func(ctx context.Context, c Call, in In) (Out, error)
	prepare []func(In) (In, error)
	restore func(In, Out) Out
	// invalid is set when the action's row is malformed, or the use case
	// was built against the row's audit rule; it then refuses to run.
	invalid error
	// malformedRow says that invalid is about who may perform the action,
	// so it is the answer for every logged-in actor.
	malformedRow bool
}

// New builds a use case and records its descriptor in deps for permission
// tests and generated documents.
//
// Optional input preparations run after authorization and before hashing.
// They must be side-effect free, including on replay. Business refusals
// belong in run so they can be recorded under the key.
//
// The use case is built invalid when its action's row is malformed (both
// Roles and AllActors, or neither) or the audit argument does not match
// the row's AuditRule. An invalid use case never runs: once the actor is
// past the login check and, for a wrong audit argument, the permission
// check, every execution fails with an error that names the action.
func New[In, Out any](
	deps *Deps,
	action Action,
	audit Audit[In, Out],
	run func(ctx context.Context, c Call, in In) (Out, error),
	prepare ...func(In) (In, error),
) UseCase[In, Out] {
	u := UseCase[In, Out]{deps: deps, action: action, audit: audit, run: run, prepare: prepare}
	// An action missing from the matrix needs no error here: the permission
	// check refuses everyone.
	if p, ok := matrix[action]; ok {
		if u.invalid = checkWho(action, p); u.invalid != nil {
			u.malformedRow = true
		} else {
			u.invalid = checkAudit(action, p.Audit, audit.target != nil)
		}
	}
	probe := func(ctx context.Context, actor Actor, key *string) error {
		p := u
		p.deps = &Deps{tx: probeTx{}, clock: deps.clock}
		var zero In
		_, err := p.execute(ctx, actor, key, zero)
		return err
	}
	deps.useCases = append(deps.useCases, Descriptor{Action: action, Audited: audit.target != nil, probe: probe})
	return u
}

// WithRestoredFields reconstructs response fields omitted from storage on
// every success, including replay. The function must be pure and use only
// prepared input covered by the request hash and the saved result.
func (u UseCase[In, Out]) WithRestoredFields(restore func(In, Out) Out) UseCase[In, Out] {
	u.restore = restore
	return u
}

// Execute runs the use case for actor.
func (u UseCase[In, Out]) Execute(ctx context.Context, actor Actor, in In) (Out, error) {
	return u.execute(ctx, actor, nil, in)
}

// ExecuteIdempotent runs the use case for actor at most once per key. The
// login and permission checks come first, on every call, so a resend is
// judged by the actor's current roles. Then, in one transaction, it locks
// the key and saves the outcome under the key:
//
//   - a business refusal rolls back the body and voids the key;
//
//   - a resend after a success returns the saved result and runs nothing;
//
//   - a resend while the first call is still running fails with
//     platform.idempotency_in_progress;
//
//   - a call that otherwise fails, panics, or dies with its process saves nothing and
//     holds no lock afterwards, so the same key may be sent again;
//
//   - a successful key with a different use case or input fails with
//     platform.idempotency_key_reused.
//
// In and Out must survive encoding/json: the input is hashed, and the
// result is stored, in that form.
func (u UseCase[In, Out]) ExecuteIdempotent(ctx context.Context, actor Actor, key string, in In) (Out, error) {
	return u.execute(ctx, actor, &key, in)
}

func (u UseCase[In, Out]) execute(ctx context.Context, actor Actor, key *string, in In) (Out, error) {
	var zero Out
	// Not logged in is a different answer from not permitted, and it comes
	// first whatever the action's row says.
	if actor.UserID == "" {
		return zero, domain.New(domain.ErrUnauthenticated)
	}
	if !Allowed(actor, u.action) {
		// A malformed row allows nobody. That is the row's fault and not
		// the actor's, so the refusal names the row.
		if u.malformedRow {
			return zero, u.invalid
		}
		return zero, domain.New(domain.ErrForbidden)
	}
	if u.invalid != nil {
		return zero, u.invalid
	}
	for _, prepare := range u.prepare {
		var err error
		in, err = prepare(in)
		if err != nil {
			return zero, err
		}
	}
	var once *idempotentCall
	if key != nil {
		var err error
		if once, err = newIdempotentCall(u.deps.idempotency, actor, *key, u.action, in); err != nil {
			return zero, err
		}
	}

	call := Call{Actor: actor, Now: u.deps.clock().UTC()}
	var out Out
	var refusal error
	err := u.deps.tx.InTx(ctx, func(ctx context.Context) error {
		var result Out
		var err error
		if once == nil {
			result, err = u.run(ctx, call, in)
		} else {
			saved, found, lookupErr := once.begin(ctx)
			if lookupErr != nil {
				return lookupErr
			}
			if saved.Refused {
				refusal = domain.New(domain.ErrIdempotencyKeyRefused)
				return nil
			}
			if found {
				return decodeResult(saved.Result, &out)
			}

			// Keep the lock outside the savepoint. Only a clean rollback
			// of the body's own refusal permits saving the marker.
			var marker *operationRefusal
			err = u.deps.tx.InTx(ctx, func(inner context.Context) error {
				var bodyErr error
				result, bodyErr = u.run(inner, call, in)
				if bodyErr != nil && isBusinessRefusal(bodyErr) {
					marker = &operationRefusal{withoutOperationRefusal(bodyErr)}
					return marker
				}
				return bodyErr
			})
			if marker != nil && err == marker {
				refusal = marker.error
				rec := IdempotencyRecord{Action: u.action, Refused: true}
				return once.store.Save(ctx, actor.UserID, once.key, rec, call.Now)
			}
		}
		if err != nil {
			return err
		}
		if err := u.audit.write(ctx, u.deps.audit, call, u.action, in, result); err != nil {
			return err
		}
		if once == nil {
			out = result
			return nil
		}
		saved, err := once.save(ctx, result, call.Now)
		if err != nil {
			return err
		}
		// Hand back what a resend will get, so the first answer and every
		// replay are the same.
		return decodeResult(saved, &out)
	})
	if err != nil {
		// A failed refusal write or commit cannot be reported as a
		// business error, even if the store returned a domain code.
		if refusal != nil && len(domain.AsErrors(err)) > 0 {
			return zero, domain.New(domain.ErrInternal)
		}
		return zero, withoutOperationRefusal(err)
	}
	if refusal != nil {
		return zero, &operationRefusal{refusal}
	}
	if u.restore != nil {
		out = u.restore(in, out)
	}
	return out, nil
}

// Descriptor describes a registered use case.
type Descriptor struct {
	Action  Action
	Audited bool
	probe   func(ctx context.Context, actor Actor, key *string) error
}

// ErrProbeReachedTx is returned by Probe when the actor passed the login
// and permission checks and execution reached the transaction.
var ErrProbeReachedTx = errors.New("usecase: probe reached transaction")

type probeTx struct{}

func (probeTx) InTx(context.Context, func(context.Context) error) error { return ErrProbeReachedTx }

// Probe executes the described use case for actor without running its body:
// the transaction is replaced by one that stops immediately. It returns
// ErrProbeReachedTx when the login and permission checks passed.
func Probe(ctx context.Context, d Descriptor, actor Actor) error { return d.probe(ctx, actor, nil) }

// ProbeIdempotent is Probe through ExecuteIdempotent.
func ProbeIdempotent(ctx context.Context, d Descriptor, actor Actor) error {
	key := "probe"
	return d.probe(ctx, actor, &key)
}
