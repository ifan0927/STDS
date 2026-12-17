package usecase_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"stds/backend/internal/platform/application/usecase"
)

// memDB is an in-memory database that behaves like PostgreSQL in the ways
// the use case framework depends on:
//
//   - a write made through a transaction's context becomes visible outside
//     only when that transaction commits; an error or a panic discards it;
//   - a nested InTx is a savepoint: its failure discards only its own writes;
//   - an idempotency lock lasts until its top-level transaction ends,
//     however it ends;
//   - every write, audit entry, and idempotency call must come with the
//     context of a transaction that is still open. Anything else fails and
//     is recorded in misuse, so a body or the framework using the wrong
//     context cannot go unnoticed.
//
// It implements usecase.TxRunner, AuditWriter, and IdempotencyStore.
type memDB struct {
	mu     sync.Mutex
	rows   []string
	audit  []usecase.AuditEntry
	keys   map[string]usecase.IdempotencyRecord
	locks  map[string]*memTx // by key, held by a top-level transaction
	txs    int               // top-level transactions started
	misuse []string

	auditErr  error // returned by Write
	saveErr   error // returned by Save
	commitErr error // makes the next top-level commit fail once
}

func newMemDB() *memDB {
	return &memDB{keys: map[string]usecase.IdempotencyRecord{}, locks: map[string]*memTx{}}
}

type memTx struct {
	parent *memTx
	open   bool
	rows   []string
	audit  []usecase.AuditEntry
	keys   map[string]usecase.IdempotencyRecord
}

func (tx *memTx) root() *memTx {
	for tx.parent != nil {
		tx = tx.parent
	}
	return tx
}

type memTxKey struct{}

// InTx implements usecase.TxRunner.
func (db *memDB) InTx(ctx context.Context, fn func(context.Context) error) (err error) {
	parent, _ := ctx.Value(memTxKey{}).(*memTx)
	tx := &memTx{parent: parent, open: true, keys: map[string]usecase.IdempotencyRecord{}}
	if parent == nil {
		db.mu.Lock()
		db.txs++
		db.mu.Unlock()
	}
	defer func() {
		p := recover()
		db.mu.Lock()
		tx.open = false
		if p == nil && err == nil {
			err = db.commit(tx)
		}
		if parent == nil {
			for k, owner := range db.locks {
				if owner == tx {
					delete(db.locks, k)
				}
			}
		}
		db.mu.Unlock()
		if p != nil {
			panic(p)
		}
	}()
	return fn(context.WithValue(ctx, memTxKey{}, tx))
}

// commit moves tx's writes into its parent, or into the database when tx is
// a top-level transaction. The caller holds db.mu.
func (db *memDB) commit(tx *memTx) error {
	if tx.parent != nil {
		tx.parent.rows = append(tx.parent.rows, tx.rows...)
		tx.parent.audit = append(tx.parent.audit, tx.audit...)
		for k, rec := range tx.keys {
			tx.parent.keys[k] = rec
		}
		return nil
	}
	if err := db.commitErr; err != nil {
		db.commitErr = nil
		return err
	}
	db.rows = append(db.rows, tx.rows...)
	db.audit = append(db.audit, tx.audit...)
	for k, rec := range tx.keys {
		db.keys[k] = rec
	}
	return nil
}

// tx returns the open transaction in ctx. The caller holds db.mu.
func (db *memDB) tx(ctx context.Context, what string) (*memTx, error) {
	tx, ok := ctx.Value(memTxKey{}).(*memTx)
	switch {
	case !ok:
		db.misuse = append(db.misuse, what+": no transaction in the context")
	case !tx.open:
		db.misuse = append(db.misuse, what+": the context's transaction has ended")
	default:
		return tx, nil
	}
	return nil, errors.New("memDB: " + db.misuse[len(db.misuse)-1])
}

// inTx reports whether ctx carries an open transaction.
func (db *memDB) inTx(ctx context.Context) bool {
	tx, ok := ctx.Value(memTxKey{}).(*memTx)
	return ok && tx.open
}

// insert is a business write, as a repository would do it.
func (db *memDB) insert(ctx context.Context, row string) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	tx, err := db.tx(ctx, "insert "+row)
	if err != nil {
		return err
	}
	tx.rows = append(tx.rows, row)
	return nil
}

// Write implements usecase.AuditWriter.
func (db *memDB) Write(ctx context.Context, e usecase.AuditEntry) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	tx, err := db.tx(ctx, "audit "+string(e.Action))
	if err != nil {
		return err
	}
	if db.auditErr != nil {
		return db.auditErr
	}
	tx.audit = append(tx.audit, e)
	return nil
}

// TryLock implements usecase.IdempotencyStore.
func (db *memDB) TryLock(ctx context.Context, actorID, key string) (bool, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	tx, err := db.tx(ctx, "lock idempotency key")
	if err != nil {
		return false, err
	}
	k := actorID + "/" + key
	if owner, held := db.locks[k]; held && owner != tx.root() {
		return false, nil
	}
	db.locks[k] = tx.root()
	return true, nil
}

// Find implements usecase.IdempotencyStore.
func (db *memDB) Find(ctx context.Context, actorID, key string) (usecase.IdempotencyRecord, bool, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	tx, err := db.tx(ctx, "find idempotency key")
	if err != nil {
		return usecase.IdempotencyRecord{}, false, err
	}
	rec, ok := db.findKey(tx, actorID+"/"+key)
	return rec, ok, nil
}

func (db *memDB) findKey(tx *memTx, k string) (usecase.IdempotencyRecord, bool) {
	for ; tx != nil; tx = tx.parent {
		if rec, ok := tx.keys[k]; ok {
			return rec, true
		}
	}
	rec, ok := db.keys[k]
	return rec, ok
}

// Save implements usecase.IdempotencyStore.
func (db *memDB) Save(ctx context.Context, actorID, key string, rec usecase.IdempotencyRecord, _ time.Time) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	tx, err := db.tx(ctx, "save idempotency key")
	if err != nil {
		return err
	}
	if db.saveErr != nil {
		return db.saveErr
	}
	k := actorID + "/" + key
	if _, exists := db.findKey(tx, k); exists {
		return fmt.Errorf("memDB: idempotency key %s already exists", k)
	}
	tx.keys[k] = rec
	return nil
}

// committed is what a reader outside any transaction sees.
type committed struct {
	rows   []string
	audit  []usecase.AuditEntry
	keys   int
	locks  int
	txs    int
	misuse []string
}

func (db *memDB) committed() committed {
	db.mu.Lock()
	defer db.mu.Unlock()
	return committed{
		rows: slices.Clone(db.rows), audit: slices.Clone(db.audit),
		keys: len(db.keys), locks: len(db.locks), txs: db.txs, misuse: slices.Clone(db.misuse),
	}
}
