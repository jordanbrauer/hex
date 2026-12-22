package modelsql_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"strings"
	"sync"
)

type recordedQuery struct {
	sql  string
	args []any
}

type recording struct {
	mu      sync.Mutex
	queries []recordedQuery
	total   int64
}

func (r *recording) add(query string, args []driver.NamedValue) {
	values := make([]any, len(args))
	for i, arg := range args {
		values[i] = arg.Value
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.queries = append(r.queries, recordedQuery{sql: query, args: values})
}

func (r *recording) take() []recordedQuery {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := r.queries
	r.queries = nil

	return out
}

type recordingConnector struct {
	rec *recording
}

func (c *recordingConnector) Connect(context.Context) (driver.Conn, error) {
	return &recordingConn{rec: c.rec}, nil
}

func (c *recordingConnector) Driver() driver.Driver {
	return recordingDriver{}
}

type recordingDriver struct{}

func (recordingDriver) Open(string) (driver.Conn, error) {
	return nil, fmt.Errorf("modelsql_test: recording driver has no DSN")
}

type recordingConn struct {
	rec *recording
}

func (c *recordingConn) Prepare(string) (driver.Stmt, error) {
	return nil, fmt.Errorf("modelsql_test: prepare unsupported")
}

func (c *recordingConn) Close() error {
	return nil
}

func (c *recordingConn) Begin() (driver.Tx, error) {
	return nil, fmt.Errorf("modelsql_test: begin unsupported")
}

func (c *recordingConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.rec.add(query, args)

	if strings.Contains(query, "COUNT(") {
		return &recordingRows{
			columns: []string{"count"},
			rows:    [][]driver.Value{{c.rec.total}},
		}, nil
	}

	return &recordingRows{columns: []string{"value"}}, nil
}

type recordingRows struct {
	columns []string
	rows    [][]driver.Value
	index   int
}

func (r *recordingRows) Columns() []string {
	return r.columns
}

func (r *recordingRows) Close() error {
	return nil
}

func (r *recordingRows) Next(dest []driver.Value) error {
	if r.index >= len(r.rows) {
		return io.EOF
	}

	copy(dest, r.rows[r.index])
	r.index++

	return nil
}

func recordingDB(rec *recording) *sql.DB {
	return sql.OpenDB(&recordingConnector{rec: rec})
}
