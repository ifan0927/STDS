package usecase

import (
	"context"
	"fmt"
)

// Exempt is an operation that runs without a logged-in actor and therefore
// without a permission check. Everything else is as for a use case: its
// writes happen in one transaction, and this package writes the audit entry
// when the action is audited.
type Exempt[In, Out any] struct {
	deps   *Deps
	action Action
	actor  Actor // the system actor of a system operation; empty otherwise
	run    func(ctx context.Context, c Call, in In) (Out, error)
	// invalid is set when the action is not a declared exemption or the
	// operation was built against its declaration; it then refuses to run.
	invalid error
}

// NewExempt builds an exempt operation and records its descriptor in deps.
// action must be listed in the exemptions of permissions.go.
//
// The operation runs in two steps. prepare runs first, outside any
// transaction: calls to external services belong here, so that no database
// transaction stays open while waiting for them, and it must not write to
// the database. apply then runs in one transaction with what prepare
// returned and does all the writes. Operations with nothing to prepare
// pass NoPrepare.
func NewExempt[In, Plan, Out any](
	deps *Deps,
	action Action,
	audit Audit[In, Out],
	prepare func(ctx context.Context, c Call, in In) (Plan, error),
	apply func(ctx context.Context, c Call, plan Plan) (Out, error),
) Exempt[In, Out] {
	e := Exempt[In, Out]{deps: deps, action: action}
	if x, ok := exemptions[action]; !ok {
		e.invalid = fmt.Errorf("usecase: %s is not a declared exemption from the permission check", action)
	} else {
		e.invalid = checkAudit(action, x.Audit, audit.target != nil)
		e.actor = Actor{UserID: x.Actor}
	}
	e.run = func(ctx context.Context, call Call, in In) (Out, error) {
		var out Out
		plan, err := prepare(ctx, call, in)
		if err != nil {
			return out, err
		}
		err = deps.tx.InTx(ctx, func(ctx context.Context) error {
			var err error
			if out, err = apply(ctx, call, plan); err != nil {
				return err
			}
			return audit.write(ctx, deps.audit, call, action, in, out)
		})
		return out, err
	}
	deps.exempt = append(deps.exempt, ExemptDescriptor{Action: action, Audited: audit.target != nil})
	return e
}

// NoPrepare is the prepare step of an exempt operation that has nothing to
// do before its transaction: apply receives the input unchanged.
func NoPrepare[In any](_ context.Context, _ Call, in In) (In, error) { return in, nil }

// Action returns the action the operation was built for.
func (e Exempt[In, Out]) Action() Action { return e.action }

// Execute runs the operation.
func (e Exempt[In, Out]) Execute(ctx context.Context, in In) (Out, error) {
	var zero Out
	if e.invalid != nil {
		return zero, e.invalid
	}
	out, err := e.run(ctx, Call{Actor: e.actor, Now: e.deps.clock().UTC()}, in)
	if err != nil {
		return zero, withoutOperationRefusal(err)
	}
	return out, nil
}

// ExemptDescriptor describes a registered exempt operation.
type ExemptDescriptor struct {
	Action  Action
	Audited bool
}
