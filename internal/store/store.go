// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package store owns the database. All SQL lives here; every query is
// parameterised, and the rest of the program sees typed rows and named
// methods.
//
// It replaces functions-mysql.rb and mysql-connect.rb, which built SQL from
// hashes over a global connection with no transactions. Each method names
// the Ruby function it came from.
//
// All access goes through a transaction, opened with Store.View or
// Store.Update. The Ruby read a row and then wrote it back in separate
// statements, which was safe only because each request was a process of its
// own and traffic was low. Store.Update keeps that code shape correct by
// running one writer at a time. See PORTING.md section 5.2.
package store

import (
	"context"
	_ "embed"
	"fmt"
	"sync"
	"time"

	"github.com/playbymail/shintolin/internal/cerrs"
	"zombiezen.com/go/sqlite"
	"zombiezen.com/go/sqlite/sqlitex"
)

const (
	// ErrNotFound is returned when the row a method was asked to read or
	// change does not exist.
	ErrNotFound = cerrs.Error("not found")
	// ErrNameTaken is returned when a user or settlement name is in use.
	ErrNameTaken = cerrs.Error("name taken")
	// ErrBadColumn is returned when a method is asked to change a column
	// it does not know. It marks a bug in the caller, not bad input.
	ErrBadColumn = cerrs.Error("bad column")
)

//go:embed schema.sql
var schemaSQL string

// Store is an open database.
type Store struct {
	pool *sqlitex.Pool
	// writer serialises Update. SQLite allows one writer at a time anyway;
	// the mutex makes the queue explicit and keeps a waiting writer from
	// timing out behind a long tick.
	writer sync.Mutex
}

// Memory is the path of a database that is kept in memory and is gone when
// the store is closed.
const Memory = ":memory:"

// Open opens the database file at path, creating it if it does not exist.
// A new file is empty; call InitSchema to create the tables.
//
// The path Memory opens a new, empty database in memory, for tests and for
// scripts that need a world to throw away. SQLite gives every connection to
// ":memory:" a database of its own, so such a store has one connection:
// its transactions, readers included, run one at a time, and a transaction
// must not start another on the same store or it will wait for itself.
func Open(path string) (*Store, error) {
	size, uri := 0, path // 0 is the pool's default size
	if path == Memory {
		// The pool refuses the bare name, which it cannot share between
		// connections; with one connection there is nothing to share.
		size, uri = 1, "file::memory:"
	}
	pool, err := sqlitex.NewPool(uri, sqlitex.PoolOptions{
		PoolSize: size,
		PrepareConn: func(conn *sqlite.Conn) error {
			return sqlitex.ExecuteTransient(conn, "PRAGMA foreign_keys = ON", nil)
		},
	})
	if err != nil {
		return nil, fmt.Errorf("open database %s: %w", path, err)
	}
	return &Store{pool: pool}, nil
}

// Close closes the database. It waits for open transactions to finish.
func (s *Store) Close() error {
	return s.pool.Close()
}

// InitSchema creates any table or index that is missing. It is safe to run
// against a database that already has the schema.
func (s *Store) InitSchema(ctx context.Context) error {
	s.writer.Lock()
	defer s.writer.Unlock()

	conn, err := s.pool.Take(ctx)
	if err != nil {
		return err
	}
	defer s.pool.Put(conn)
	if err := sqlitex.ExecuteScript(conn, schemaSQL, nil); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}
	for _, c := range addedColumns {
		if err := addColumn(conn, c.table, c.column, c.definition); err != nil {
			return fmt.Errorf("apply schema: %w", err)
		}
	}
	for _, c := range droppedColumns {
		if err := dropColumn(conn, c.table, c.column); err != nil {
			return fmt.Errorf("apply schema: %w", err)
		}
	}
	return nil
}

// addedColumns lists the columns that schema.sql gained after databases
// were already in use. CREATE TABLE IF NOT EXISTS leaves such a database as
// it is, so InitSchema adds each column that is missing.
var addedColumns = []struct{ table, column, definition string }{
	{"users", "is_admin", "INTEGER NOT NULL DEFAULT 0 CHECK (is_admin IN (0, 1))"},
}

// droppedColumns lists the columns that schema.sql lost after databases
// were already in use, which InitSchema drops from a database that still
// has them.
var droppedColumns = []struct{ table, column string }{
	// The per-session CSRF value, removed at the end of cutover:
	// http.CrossOriginProtection is the check now (PORTING.md section 5.5).
	{"sessions", "csrf"},
}

// addColumn adds a column to a table that lacks it. The names are fixed
// strings from addedColumns, never input.
func addColumn(conn *sqlite.Conn, table, column, definition string) error {
	found, err := hasColumn(conn, table, column)
	if err != nil || found {
		return err
	}
	return sqlitex.Execute(conn, "ALTER TABLE "+table+" ADD COLUMN "+column+" "+definition, nil)
}

// hasColumn reports whether a table has a column.
func hasColumn(conn *sqlite.Conn, table, column string) (bool, error) {
	found := false
	err := sqlitex.Execute(conn, "SELECT 1 FROM pragma_table_info(?) WHERE name = ?", &sqlitex.ExecOptions{
		Args:       []any{table, column},
		ResultFunc: func(*sqlite.Stmt) error { found = true; return nil },
	})
	return found, err
}

// dropColumn drops a column from a table that has it. The names are fixed
// strings from droppedColumns, never input.
func dropColumn(conn *sqlite.Conn, table, column string) error {
	found, err := hasColumn(conn, table, column)
	if err != nil || !found {
		return err
	}
	return sqlitex.Execute(conn, "ALTER TABLE "+table+" DROP COLUMN "+column, nil)
}

// Backup writes a copy of the database to a new file at path, with SQLite's
// VACUUM INTO. The copy is one consistent snapshot, taken without stopping
// the server: it does not wait for writers, and they do not wait for it.
// Copying the database file instead can catch it between the main file and
// its write-ahead log. path must not exist, or must be an empty file, and
// its directory must exist.
func (s *Store) Backup(ctx context.Context, path string) error {
	conn, err := s.pool.Take(ctx)
	if err != nil {
		return err
	}
	defer s.pool.Put(conn)
	if err := sqlitex.Execute(conn, "VACUUM INTO ?", &sqlitex.ExecOptions{Args: []any{path}}); err != nil {
		return fmt.Errorf("back up to %s: %w", path, err)
	}
	return nil
}

// Tx is an open transaction. Its methods are the queries. A Tx is valid
// only inside the function it was passed to, and must not be used from
// another goroutine.
type Tx struct {
	conn *sqlite.Conn
}

// View runs fn in a read transaction, so fn sees one consistent snapshot
// however many queries it makes. It does not wait for writers. fn must not
// call methods that write.
func (s *Store) View(ctx context.Context, fn func(tx *Tx) error) (err error) {
	conn, err := s.pool.Take(ctx)
	if err != nil {
		return err
	}
	defer s.pool.Put(conn)
	defer sqlitex.Transaction(conn)(&err)
	return fn(&Tx{conn: conn})
}

// Update runs fn in a write transaction. If fn returns an error or panics,
// nothing it did is kept. Only one Update runs at a time: each
// state-changing request, and each tick, is one Update.
func (s *Store) Update(ctx context.Context, fn func(tx *Tx) error) (err error) {
	s.writer.Lock()
	defer s.writer.Unlock()

	conn, err := s.pool.Take(ctx)
	if err != nil {
		return err
	}
	defer s.pool.Put(conn)
	end, err := sqlitex.ImmediateTransaction(conn)
	if err != nil {
		return err
	}
	defer end(&err)
	return fn(&Tx{conn: conn})
}

// exec runs a statement that returns no rows.
func (tx *Tx) exec(query string, args ...any) error {
	return sqlitex.Execute(tx.conn, query, &sqlitex.ExecOptions{Args: args})
}

// query runs a statement and calls row for each result row.
func (tx *Tx) query(query string, row func(stmt *sqlite.Stmt) error, args ...any) error {
	return sqlitex.Execute(tx.conn, query, &sqlitex.ExecOptions{Args: args, ResultFunc: row})
}

// queryInt runs a statement that returns at most one row of one integer.
// found is false when there was no row.
func (tx *Tx) queryInt(query string, args ...any) (n int, found bool, err error) {
	err = tx.query(query, func(stmt *sqlite.Stmt) error {
		n, found = stmt.ColumnInt(0), true
		return nil
	}, args...)
	return n, found, err
}

// changed reports whether the last statement changed any row.
func (tx *Tx) changed() bool {
	return tx.conn.Changes() > 0
}

// noUpperBound is the bound mysql_bounded_update used for an increase when
// the caller gave none: "an arbitrarily large number".
const noUpperBound = 1_000_000

// bounded adds change to one integer column of one row, stopping at bound,
// and returns the amount the value actually changed by. A positive change
// treats bound as a ceiling and a negative change treats it as a floor.
//
// table, column and where are fixed strings chosen by the callers in this
// package, never input. where must number its placeholders (?1, ?2, ...);
// args fills them, and where must select exactly one row. If it selects
// none, bounded returns ErrNotFound.
//
// Ruby: mysql_bounded_update. As there, a value already beyond the bound is
// pulled back to it: an AP total above the maximum drops to the maximum the
// next time AP is added, and the returned amount is then negative. The Ruby
// read the row and wrote it back in two statements; so does this, inside
// the caller's transaction.
func (tx *Tx) bounded(table, column, where string, args []any, change, bound int) (int, error) {
	current, found, err := tx.queryInt("SELECT "+column+" FROM "+table+" WHERE "+where, args...)
	if err != nil {
		return 0, err
	}
	if !found {
		return 0, fmt.Errorf("%s: %w", table, ErrNotFound)
	}
	if change == 0 {
		return 0, nil
	}
	next := current + change
	if change > 0 {
		next = min(next, bound)
	} else {
		next = max(next, bound)
	}
	// The new value takes the next number after the ones where uses.
	setArgs := append(append(make([]any, 0, len(args)+1), args...), next)
	set := fmt.Sprintf("UPDATE %s SET %s = ?%d WHERE %s", table, column, len(setArgs), where)
	if err := tx.exec(set, setArgs...); err != nil {
		return 0, err
	}
	return next - current, nil
}

// unix converts a time to the integer the database stores. The zero time,
// meaning "never", is stored as 0.
func unix(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

// fromUnix is the inverse of unix. Times come back in UTC.
func fromUnix(n int64) time.Time {
	if n == 0 {
		return time.Time{}
	}
	return time.Unix(n, 0).UTC()
}
