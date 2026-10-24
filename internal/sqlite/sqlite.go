// Package sqlite is Hewn's storage: the only package that uses database/sql.
//
// A DB holds a single writer connection and a small reader pool on one SQLite
// file in WAL mode (design §10.3). Callers never see a *sql.DB: they run a
// function inside DB.Read (a read-only transaction on the reader pool) or
// DB.Write (BEGIN IMMEDIATE on the writer), and every query is a *Tx method
// that takes the user's id. Rows are translated into training types here;
// sql.ErrNoRows becomes a training not_found error at this edge.
//
// Litestream replicates the file, so this package never checkpoints with
// RESTART or TRUNCATE and never deletes the -wal or -shm files.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver

	"github.com/thompson-ad/hewn/internal/training"
)

// DB is an open Hewn database.
type DB struct {
	writer *sql.DB
	reader *sql.DB
	path   string
}

// Open opens the database file at path, creating it if it does not exist.
// It does not migrate; call Migrate.
func Open(ctx context.Context, path string) (*DB, error) {
	base := "file:" + (&url.URL{Path: path}).EscapedPath() +
		"?_pragma=busy_timeout(10000)&_pragma=foreign_keys(1)&_pragma=temp_store(MEMORY)"
	writer, err := sql.Open("sqlite", base+"&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_txlock=immediate")
	if err != nil {
		return nil, fmt.Errorf("open writer: %w", err)
	}
	writer.SetMaxOpenConns(1)
	writer.SetMaxIdleConns(1)
	writer.SetConnMaxLifetime(0)
	writer.SetConnMaxIdleTime(0)
	// The writer connects first so WAL mode is set before any reader opens the file.
	if err := writer.PingContext(ctx); err != nil {
		_ = writer.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	reader, err := sql.Open("sqlite", base+"&_pragma=query_only(1)")
	if err != nil {
		_ = writer.Close()
		return nil, fmt.Errorf("open reader: %w", err)
	}
	reader.SetMaxOpenConns(4)
	reader.SetMaxIdleConns(4)
	if err := reader.PingContext(ctx); err != nil {
		_ = writer.Close()
		_ = reader.Close()
		return nil, fmt.Errorf("open %s for reading: %w", path, err)
	}
	return &DB{writer: writer, reader: reader, path: path}, nil
}

// Path is the database file's path.
func (db *DB) Path() string { return db.path }

// Close closes both handles.
func (db *DB) Close() error {
	return errors.Join(db.reader.Close(), db.writer.Close())
}

// Ping runs SELECT 1 on the reader pool (the /up check).
func (db *DB) Ping(ctx context.Context) error {
	var one int
	return db.reader.QueryRowContext(ctx, "SELECT 1").Scan(&one)
}

// Tx is one transaction. Its methods are the only way queries run.
type Tx struct {
	ctx context.Context
	tx  *sql.Tx
}

// Context is the context the transaction runs under. Pass it, not an outer
// context, to anything called inside the transaction.
func (tx *Tx) Context() context.Context { return tx.ctx }

type writeKey struct{}

// ErrNestedWrite is returned by Write when it is called inside another Write.
var ErrNestedWrite = errors.New("sqlite: Write called inside a Write (the writer has one connection)")

// Read runs fn in a read-only transaction on the reader pool. The
// transaction is rolled back when fn returns.
func (db *DB) Read(ctx context.Context, fn func(*Tx) error) error {
	stx, err := db.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return fmt.Errorf("begin read: %w", err)
	}
	defer func() { _ = stx.Rollback() }()
	return fn(&Tx{ctx: ctx, tx: stx})
}

// Write runs fn in a BEGIN IMMEDIATE transaction on the writer, waiting for
// the writer as long as ctx allows. It commits when fn returns nil and rolls
// back otherwise, including on a panic, which it re-raises. Write refuses to
// run inside another Write's context.
func (db *DB) Write(ctx context.Context, fn func(*Tx) error) error {
	return db.WriteWithin(ctx, 0, fn)
}

// WriteWithin is Write, waiting at most wait for the writer, which takes one
// write at a time (0 waits as long as ctx allows). A write that can't have it
// in time is busy (training.Busy) and fn never runs. Only the wait is
// bounded: once the write has the writer, its transaction runs under ctx
// (decision 0050).
func (db *DB) WriteWithin(ctx context.Context, wait time.Duration, fn func(*Tx) error) (err error) {
	if ctx.Value(writeKey{}) != nil {
		return ErrNestedWrite
	}
	ctx = context.WithValue(ctx, writeKey{}, true)
	conn, err := db.acquireWriter(ctx, wait)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }() // after the rollback below: back to the pool
	stx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin write: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = stx.Rollback()
		}
	}()
	if err := fn(&Tx{ctx: ctx, tx: stx}); err != nil {
		return err
	}
	if err := stx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	committed = true
	return nil
}

// acquireWriter takes the writer's one connection, waiting at most wait (0:
// as long as ctx allows). Running out of the wait is busy; ctx ending first
// is ctx's error.
func (db *DB) acquireWriter(ctx context.Context, wait time.Duration) (*sql.Conn, error) {
	actx := ctx
	if wait > 0 {
		var cancel context.CancelFunc
		actx, cancel = context.WithTimeout(ctx, wait)
		defer cancel()
	}
	conn, err := db.writer.Conn(actx)
	switch {
	case err == nil:
		return conn, nil
	case ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded):
		return nil, training.Busy()
	default:
		return nil, fmt.Errorf("acquire the writer: %w", err)
	}
}

// VacuumInto writes a consistent copy of the database to path, which must not
// exist (the pre-migration snapshot and the test template both use it).
func (db *DB) VacuumInto(ctx context.Context, path string) error {
	_, err := db.writer.ExecContext(ctx, "VACUUM INTO ?", path)
	return err
}

// RowCounts counts the rows of every table except SQLite's and Litestream's
// own (_litestream_*). Tests use it to prove a preview wrote nothing; it is
// the same comparison restore-check makes.
func (db *DB) RowCounts(ctx context.Context) (map[string]int, error) {
	tables, err := db.tables(ctx)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, t := range tables {
		var n int
		// The name comes from sqlite_schema, not from input; identifiers cannot be bound.
		q := `SELECT count(*) FROM "` + strings.ReplaceAll(t, `"`, `""`) + `"`
		if err := db.reader.QueryRowContext(ctx, q).Scan(&n); err != nil {
			return nil, fmt.Errorf("count %s: %w", t, err)
		}
		counts[t] = n
	}
	return counts, nil
}

// tables lists the application's tables.
func (db *DB) tables(ctx context.Context) ([]string, error) {
	rows, err := db.reader.QueryContext(ctx, `SELECT name FROM sqlite_schema
		WHERE type = 'table' AND name NOT LIKE 'sqlite\_%' ESCAPE '\' AND name NOT LIKE '\_litestream\_%' ESCAPE '\'
		ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list tables: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		tables = append(tables, name)
	}
	return tables, rows.Err()
}
