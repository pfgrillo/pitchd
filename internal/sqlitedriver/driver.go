// Package sqlitedriver registers a stub sqlite driver for compile-time checks.
// Replace with: _ "modernc.org/sqlite" or _ "github.com/mattn/go-sqlite3"
package sqlitedriver

import (
	"database/sql"
	"database/sql/driver"
	"io"
)

func init() {
	sql.Register("sqlite", &stubDriver{})
}

type stubDriver struct{}
type stubConn struct{}
type stubStmt struct{}
type stubRows struct{}
type stubResult struct{}
type stubTx struct{}

func (d *stubDriver) Open(name string) (driver.Conn, error) { return &stubConn{}, nil }
func (c *stubConn) Prepare(query string) (driver.Stmt, error) { return &stubStmt{}, nil }
func (c *stubConn) Close() error  { return nil }
func (c *stubConn) Begin() (driver.Tx, error) { return &stubTx{}, nil }
func (s *stubStmt) Close() error { return nil }
func (s *stubStmt) NumInput() int { return -1 }
func (s *stubStmt) Exec(args []driver.Value) (driver.Result, error) { return &stubResult{}, nil }
func (s *stubStmt) Query(args []driver.Value) (driver.Rows, error) { return &stubRows{}, nil }
func (r *stubRows) Columns() []string { return nil }
func (r *stubRows) Close() error { return nil }
func (r *stubRows) Next(dest []driver.Value) error { return io.EOF }
func (r *stubResult) LastInsertId() (int64, error) { return 0, nil }
func (r *stubResult) RowsAffected() (int64, error) { return 0, nil }
func (t *stubTx) Commit() error { return nil }
func (t *stubTx) Rollback() error { return nil }
