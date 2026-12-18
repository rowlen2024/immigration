package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// Exercise the real GORM Begin/Commit/Rollback path without opening a socket.
type txConnector struct{}
type txConnection struct{}
type testTransaction struct{}

func (txConnector) Connect(context.Context) (driver.Conn, error) { return txConnection{}, nil }
func (txConnector) Driver() driver.Driver                        { return nil }
func (txConnection) Prepare(string) (driver.Stmt, error)         { return nil, errors.New("unexpected SQL") }
func (txConnection) Close() error                                { return nil }
func (txConnection) Begin() (driver.Tx, error)                   { return testTransaction{}, nil }
func (testTransaction) Commit() error                            { return nil }
func (testTransaction) Rollback() error                          { return nil }

func TestTransactionReuse(t *testing.T) {
	db := sql.OpenDB(txConnector{})
	defer db.Close()
	g, err := gorm.Open(mysql.New(mysql.Config{Conn: db, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	defer SetDefaultDB(nil)
	rollback := errors.New("intentional rollback")
	ok := func(*Repository) error { return nil }
	for _, tc := range []struct {
		name                          string
		instanceFirst, instanceSecond bool
		firstErr                      error
	}{
		{"commit_then_global", false, false, nil},
		{"rollback_then_global", false, false, rollback},
		{"instance_then_global", true, false, nil},
		{"instance_then_instance", true, true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := New(g)
			first, second := Tx, Tx
			if tc.instanceFirst {
				first = root.Tx
			}
			if tc.instanceSecond {
				second = root.Tx
			}
			if err := first(func(*Repository) error { return tc.firstErr }); !errors.Is(err, tc.firstErr) {
				t.Fatalf("first transaction: %v", err)
			}
			if err := second(ok); err != nil {
				t.Fatalf("second transaction: %v", err)
			}
		})
	}
	t.Run("overlapping", func(t *testing.T) {
		New(g)
		if err := Tx(func(*Repository) error { return Tx(ok) }); err != nil {
			t.Fatal(err)
		}
	})
	SetDefaultDB(nil)
	if err := Tx(ok); !errors.Is(err, ErrTxNotReady) {
		t.Errorf("expected ErrTxNotReady, got %v", err)
	}
}
