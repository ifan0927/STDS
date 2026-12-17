// Package usecase is the only way application code runs a use case.
//
// Every use case is built with New and invoked with Execute, which always:
//  1. checks the actor's permission for the use case's Action,
//  2. runs the use case inside one transaction,
//  3. writes an audit entry in the same transaction when the use case is audited.
//
// Use case bodies only load data, call domain functions, and save results.
package usecase

import (
	"context"
	"errors"
	"time"

	"stds/backend/internal/platform/domain"
)

// Actor is the authenticated person performing a use case.
type Actor struct {
	UserID string
	Roles  []Role
}

// Call is what a use case body receives besides its input.
type Call struct {
	Actor Actor
	Now   time.Time // pass to domain functions; domain code never reads the clock
}

// TxRunner runs fn in one database transaction. Repositories pick the
// transaction up from the context passed to fn.
type TxRunner interface {
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// AuditEntry records one audited use case execution.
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

// Deps are the shared dependencies of every use case.
type Deps struct {
	Tx    TxRunner
	Audit AuditWriter
	Clock func() time.Time
}

// Audit decides whether and how a use case is audited. Every use case must
// choose explicitly with NoAudit or AuditTarget.
type Audit[In, Out any] struct {
	target func(In, Out) (targetType, targetID string)
}

// NoAudit marks a use case that changes nothing worth auditing (reads).
func NoAudit[In, Out any]() Audit[In, Out] { return Audit[In, Out]{} }

// AuditTarget marks an audited use case; fn names the affected record.
func AuditTarget[In, Out any](fn func(In, Out) (targetType, targetID string)) Audit[In, Out] {
	return Audit[In, Out]{target: fn}
}

// UseCase is a permission-checked, transactional, optionally audited operation.
type UseCase[In, Out any] struct {
	deps   *Deps
	action Action
	audit  Audit[In, Out]
	run    func(ctx context.Context, c Call, in In) (Out, error)
}

// New builds a use case and records its descriptor for permission tests and
// generated documents.
func New[In, Out any](
	deps *Deps,
	action Action,
	audit Audit[In, Out],
	run func(ctx context.Context, c Call, in In) (Out, error),
) UseCase[In, Out] {
	u := UseCase[In, Out]{deps: deps, action: action, audit: audit, run: run}
	register(Descriptor{
		Action:  action,
		Audited: audit.target != nil,
		probe: func(ctx context.Context, actor Actor) error {
			p := u
			p.deps = &Deps{Tx: probeTx{}, Clock: deps.Clock}
			var zero In
			_, err := p.Execute(ctx, actor, zero)
			return err
		},
	})
	return u
}

// Execute runs the use case for actor.
func (u UseCase[In, Out]) Execute(ctx context.Context, actor Actor, in In) (Out, error) {
	var out Out
	if !Allowed(actor.Roles, u.action) {
		return out, domain.New(domain.ErrForbidden)
	}
	call := Call{Actor: actor, Now: u.deps.Clock().UTC()}
	err := u.deps.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		out, err = u.run(ctx, call, in)
		if err != nil {
			return err
		}
		if u.audit.target == nil {
			return nil
		}
		targetType, targetID := u.audit.target(in, out)
		return u.deps.Audit.Write(ctx, AuditEntry{
			OccurredAt: call.Now,
			ActorID:    actor.UserID,
			Action:     u.action,
			TargetType: targetType,
			TargetID:   targetID,
		})
	})
	if err != nil {
		var zero Out
		return zero, err
	}
	return out, nil
}

// Descriptor describes a registered use case.
type Descriptor struct {
	Action  Action
	Audited bool
	probe   func(ctx context.Context, actor Actor) error
}

// ErrProbeReachedTx is returned by Probe when the actor passed the
// permission check and execution reached the transaction.
var ErrProbeReachedTx = errors.New("usecase: probe reached transaction")

type probeTx struct{}

func (probeTx) InTx(context.Context, func(context.Context) error) error { return ErrProbeReachedTx }

// Probe executes the described use case for actor without running its body:
// the transaction is replaced by one that stops immediately. It returns
// ErrProbeReachedTx when the permission check passed.
func Probe(ctx context.Context, d Descriptor, actor Actor) error { return d.probe(ctx, actor) }

var registered []Descriptor

func register(d Descriptor) { registered = append(registered, d) }

// Registered returns the descriptors of every use case built so far.
func Registered() []Descriptor { return append([]Descriptor(nil), registered...) }
