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

// txConnector 在无网络的测试中记录数据库驱动收到的提交和回滚。
type txConnector struct {
	// commits 为已提交的事务数。
	commits int
	// rollbacks 为已回滚的事务数。
	rollbacks int
}

// txConnection 模拟独立连接及其当前事务。
type txConnection struct {
	// stats 汇总同一连接池内的事务结果。
	stats *txConnector
}

// Connect 为每个并行事务提供独立连接。
func (c *txConnector) Connect(context.Context) (driver.Conn, error) {
	return &txConnection{
		stats: c,
	}, nil
}

// Driver 不需要通过驱动名称打开连接。
func (*txConnector) Driver() driver.Driver { return nil }

// Prepare 拒绝测试范围外的 SQL 操作。
func (*txConnection) Prepare(string) (driver.Stmt, error) { return nil, errors.New("未预期的 SQL") }

// Close 结束模拟连接。
func (*txConnection) Close() error { return nil }

// Begin 在当前模拟连接上开启事务。
func (c *txConnection) Begin() (driver.Tx, error) { return c, nil }

// Commit 记录一次提交。
func (c *txConnection) Commit() error {
	c.stats.commits++
	return nil
}

// Rollback 记录一次回滚。
func (c *txConnection) Rollback() error {
	c.stats.rollbacks++
	return nil
}

// TestTransactionReuse 核对提交、回滚和事务重叠时根仓储仍使用原连接池。
func TestTransactionReuse(t *testing.T) {
	stats := &txConnector{}
	db := sql.OpenDB(stats)
	defer db.Close()
	g, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      db,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{
		DisableAutomaticPing: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	root := New(g)
	rollback := errors.New("主动回滚")
	for _, want := range []error{nil, rollback, nil} {
		err := root.Tx(func(tx *Repository) error {
			if tx.db == root.db || tx.Page.db != tx.db || tx.Project.db != tx.db {
				t.Fatal("子仓储未共享当前事务")
			}
			return want
		})
		if !errors.Is(err, want) {
			t.Fatalf("事务返回 %v，期望 %v", err, want)
		}
	}
	if stats.commits != 2 || stats.rollbacks != 1 {
		t.Fatal("提交或回滚次数不符", stats)
	}
	// 在前一个事务尚未结束时，通过同一根仓储再开启独立事务。
	err = root.Tx(func(first *Repository) error {
		return root.Tx(func(second *Repository) error {
			if first.db.Statement.ConnPool == second.db.Statement.ConnPool {
				t.Fatal("两个独立事务复用了同一个事务连接")
			}
			return nil
		})
	})
	if err != nil || stats.commits != 4 || stats.rollbacks != 1 {
		t.Fatal("重叠事务未独立提交", err, stats)
	}
}
