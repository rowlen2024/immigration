package repository

import (
	"errors"
	"sync/atomic"

	"gorm.io/gorm"
)

var defaultDB atomic.Pointer[gorm.DB]

// ErrTxNotReady is returned by Tx when SetDefaultDB hasn't been called.
var ErrTxNotReady = errors.New("repository: Tx called before SetDefaultDB")

// SetDefaultDB stores the shared DB connection for use by package-level Tx.
// Called once at startup.
func SetDefaultDB(db *gorm.DB) {
	defaultDB.Store(db)
}

// Tx executes fn within a database transaction, passing a Repository whose
// repos all share the same tx. Returns ErrTxNotReady if SetDefaultDB wasn't
// called (e.g. in tests). Any error from fn triggers a rollback.
func Tx(fn func(txRepo *Repository) error) error {
	return withTransaction(defaultDB.Load(), fn)
}

func withTransaction(db *gorm.DB, fn func(*Repository) error) error {
	if db == nil {
		return ErrTxNotReady
	}
	return db.Transaction(func(tx *gorm.DB) error {
		return fn(newRepository(tx))
	})
}
