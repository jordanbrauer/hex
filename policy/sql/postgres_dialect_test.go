package sql_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jordanbrauer/hex/policy"
	policysql "github.com/jordanbrauer/hex/policy/sql"
)

type capturedCall struct {
	query string
	args  []string
}

type queryRecorder struct {
	mu      sync.Mutex
	execs   []capturedCall
	queries []capturedCall
	begins  int
	commits int
}

func (r *queryRecorder) recordExec(query string, args []driver.NamedValue) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.execs = append(r.execs, capturedCall{query: query, args: namedArgs(args)})
}

func (r *queryRecorder) recordQuery(query string, args []driver.NamedValue) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.queries = append(r.queries, capturedCall{query: query, args: namedArgs(args)})
}

func (r *queryRecorder) recordBegin() {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.begins++
}

func (r *queryRecorder) recordCommit() {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.commits++
}

func (r *queryRecorder) snapshotExecs() []capturedCall {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]capturedCall(nil), r.execs...)
}

func (r *queryRecorder) snapshotQueries() []capturedCall {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]capturedCall(nil), r.queries...)
}

func (r *queryRecorder) snapshotCounts() (begins, commits int) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.begins, r.commits
}

func namedArgs(args []driver.NamedValue) []string {
	out := make([]string, len(args))
	for i, arg := range args {
		out[i] = fmt.Sprint(arg.Value)
	}

	return out
}

type captureDriver struct {
	rec *queryRecorder
}

func (d *captureDriver) Open(string) (driver.Conn, error) {
	return &captureConn{rec: d.rec}, nil
}

type captureConn struct {
	rec *queryRecorder
}

func (c *captureConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("capture driver: Prepare is unsupported")
}

func (c *captureConn) Close() error { return nil }

func (c *captureConn) Begin() (driver.Tx, error) {
	c.rec.recordBegin()

	return &captureTx{rec: c.rec}, nil
}

func (c *captureConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return c.Begin()
}

func (c *captureConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.rec.recordExec(query, args)

	return driver.RowsAffected(0), nil
}

func (c *captureConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.rec.recordQuery(query, args)

	return &captureRows{columns: []string{"kind", "subject", "object", "action", "effect"}}, nil
}

type captureTx struct {
	rec *queryRecorder
}

func (tx *captureTx) Commit() error {
	tx.rec.recordCommit()

	return nil
}

func (tx *captureTx) Rollback() error { return nil }

type captureRows struct {
	columns []string
}

func (r *captureRows) Columns() []string { return r.columns }

func (r *captureRows) Close() error { return nil }

func (r *captureRows) Next([]driver.Value) error { return io.EOF }

var captureDriverSeq atomic.Uint64

func openPostgresCapture(t *testing.T) (*policysql.Store, *queryRecorder) {
	t.Helper()

	name := fmt.Sprintf("policysql-capture-%d", captureDriverSeq.Add(1))
	rec := &queryRecorder{}

	sql.Register(name, &captureDriver{rec: rec})

	conn, err := sql.Open(name, "capture")
	if err != nil {
		t.Fatalf("sql.Open(capture): %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	store, err := policysql.New(conn, policysql.Options{Dialect: policysql.Postgres})
	if err != nil {
		t.Fatalf("policy/sql.New: %v", err)
	}

	return store, rec
}

//nolint:gocognit,funlen // sequential dialect assertions cover every adapter query shape.
func TestStore_postgresDialectBindsEveryAdapterQuery(t *testing.T) {
	ctx := context.Background()
	store, rec := openPostgresCapture(t)

	assertQuery := func(call capturedCall, wantQueryFragments []string, wantArgs ...string) {
		t.Helper()

		if strings.Contains(call.query, "?") {
			t.Errorf("query retains ? placeholder: %q", call.query)
		}

		if !strings.Contains(call.query, "$1") {
			t.Errorf("query lacks numbered placeholder: %q", call.query)
		}

		for _, fragment := range wantQueryFragments {
			if !strings.Contains(call.query, fragment) {
				t.Errorf("query %q missing %q", call.query, fragment)
			}
		}

		if len(call.args) != len(wantArgs) {
			t.Errorf("query args = %v, want %v", call.args, wantArgs)

			return
		}

		for i, want := range wantArgs {
			if call.args[i] != want {
				t.Errorf("query arg %d = %q, want %q", i, call.args[i], want)
			}
		}
	}

	if err := store.AddPolicy("p", "p", []string{"alice", "/data", "read"}); err != nil {
		t.Fatalf("AddPolicy grant: %v", err)
	}

	execs := rec.snapshotExecs()
	assertQuery(execs[len(execs)-1],
		[]string{"INSERT INTO", "authz_rules", "VALUES ($1, $2, $3, $4, $5)"},
		"grant", "alice", "/data", "read", "allow")

	if err := store.AddPolicy("g", "g", []string{"alice", "admin"}); err != nil {
		t.Fatalf("AddPolicy role: %v", err)
	}

	execs = rec.snapshotExecs()
	assertQuery(execs[len(execs)-1],
		[]string{"INSERT INTO", "authz_rules", "VALUES ($1, $2, $3, $4, $5)"},
		"role", "alice", "admin", "", "")

	if err := store.RemovePolicy("p", "p", []string{"alice", "/data", "read"}); err != nil {
		t.Fatalf("RemovePolicy: %v", err)
	}

	execs = rec.snapshotExecs()
	assertQuery(execs[len(execs)-1],
		[]string{"DELETE FROM", "authz_rules", `"action" = $1`, `"effect" = $2`, `"kind" = $3`, `"object" = $4`, `"subject" = $5`},
		"read", "allow", "grant", "/data", "alice")

	if err := store.RemoveFilteredPolicy("p", "p", 1, "/data", "read"); err != nil {
		t.Fatalf("RemoveFilteredPolicy grant: %v", err)
	}

	execs = rec.snapshotExecs()
	assertQuery(execs[len(execs)-1],
		[]string{"DELETE FROM", "authz_rules", `"kind" = $1`, `"object" = $2`, `"action" = $3`},
		"grant", "/data", "read")

	if err := store.RemoveFilteredPolicy("g", "g", 0, "alice"); err != nil {
		t.Fatalf("RemoveFilteredPolicy role: %v", err)
	}

	execs = rec.snapshotExecs()
	assertQuery(execs[len(execs)-1],
		[]string{"DELETE FROM", "authz_rules", `"kind" = $1`, `"subject" = $2`},
		"role", "alice")

	if _, err := store.List(ctx, policysql.Filter{Kind: policysql.KindGrant, Subject: "alice"}); err != nil {
		t.Fatalf("List: %v", err)
	}

	queries := rec.snapshotQueries()
	assertQuery(queries[len(queries)-1],
		[]string{"SELECT", "authz_rules", `"kind" = $1`, `"subject" = $2`},
		"grant", "alice")

	if _, err := store.List(ctx, policysql.Filter{Object: "/data", Action: "read", Effect: "deny"}); err != nil {
		t.Fatalf("List with fields: %v", err)
	}

	queries = rec.snapshotQueries()
	assertQuery(queries[len(queries)-1],
		[]string{"WHERE", `"action" = $1`, `"effect" = $2`, `"object" = $3`},
		"read", "deny", "/data")

	enf, err := policy.NewFromString(readModel(t, "effect_model.conf"), policy.NewMemoryAdapterWithPolicies([][]string{
		{"p", "alice", "*", "read", "allow"},
		{"p", "alice", "/secrets", "read", "deny"},
		{"g", "alice", "reader"},
	}))
	if err != nil {
		t.Fatalf("policy.NewFromString: %v", err)
	}

	beforeSave := len(rec.snapshotExecs())

	if err := store.SavePolicy(enf.GetModel()); err != nil {
		t.Fatalf("SavePolicy: %v", err)
	}

	begins, commits := rec.snapshotCounts()
	if begins != 1 || commits != 1 {
		t.Errorf("SavePolicy transactions = %d begins, %d commits; want 1, 1", begins, commits)
	}

	execs = rec.snapshotExecs()[beforeSave:]
	var inserts []capturedCall
	var deletes int

	for _, call := range execs {
		if strings.Contains(call.query, "DELETE FROM") && strings.Contains(call.query, "authz_rules") {
			deletes++
		}

		if strings.Contains(call.query, "?") {
			t.Errorf("SavePolicy query retains ? placeholder: %q", call.query)
		}

		if strings.HasPrefix(call.query, "INSERT INTO") && strings.Contains(call.query, "authz_rules") {
			inserts = append(inserts, call)
		}
	}

	if deletes != 1 {
		t.Errorf("SavePolicy deletes = %d, want 1", deletes)
	}

	if len(inserts) != 3 {
		t.Fatalf("SavePolicy inserts = %d, want 3", len(inserts))
	}

	for _, insert := range inserts {
		if !strings.Contains(insert.query, "VALUES ($1, $2, $3, $4, $5)") {
			t.Errorf("SavePolicy insert query = %q, want numbered placeholders", insert.query)
		}
	}
}
