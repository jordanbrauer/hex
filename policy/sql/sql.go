// Package sql implements the hex/policy Adapter contract over a database/sql
// connection supplied by hex/db.
//
// Rules are stored in a neutral authz_rules table with kind, subject, object,
// action, and effect columns. Casbin's policy rows (p) map to kind "grant"
// with effect "allow" or "deny"; grouping rows (g) map to kind "role" role
// assignments with empty action and effect. The schema never leaks Casbin's
// table or column names, so the engine behind hex/policy can change without
// reshaping application migrations.
//
// The package ships embedded up/down SQL migration files for SQLite and
// Postgres. Call MigrationSQL to emit them from an application migration, or
// Migrate to create the table directly in tests and tooling. LoadPolicy,
// SavePolicy, and the incremental add/remove methods all use the connection's
// dialect placeholder syntax, and SavePolicy replaces the stored rules in a
// single transaction. Reload rules through the Casbin Enforcer's LoadPolicy
// method; the adapter re-reads authz_rules on every load.
package sql

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/jordanbrauer/hex/errors"
	"github.com/jordanbrauer/hex/policy"
)

// Dialect names a supported SQL backend.
type Dialect string

const (
	// SQLite is the SQLite dialect.
	SQLite Dialect = "sqlite"

	// Postgres is the PostgreSQL dialect.
	Postgres Dialect = "postgres"
)

// Kind names the kind of neutral authorization rule stored in authz_rules.
type Kind string

const (
	// KindGrant is a permission grant matching a Casbin p row.
	KindGrant Kind = "grant"

	// KindRole is a role assignment matching a Casbin g row.
	KindRole Kind = "role"
)

// Effect values supported for grant rules.
const (
	// EffectAllow permits a matching request.
	EffectAllow = "allow"

	// EffectDeny denies a matching request.
	EffectDeny = "deny"
)

const (
	migrationUp   = "000001_create_authz_rules.up.sql"
	migrationDown = "000001_create_authz_rules.down.sql"
)

//go:embed migrations/sqlite/*.sql migrations/postgres/*.sql
var migrationsFS embed.FS

// Canonical policy SQL errors. Messages are safe to surface: none carries a
// rule value or backend detail.
var (
	// ErrInvalidConfig means the database, dialect, or options are invalid.
	ErrInvalidConfig = errors.Invalid("policy.sql.invalid_config", "invalid policy SQL configuration")

	// ErrInvalidRule means a rule, filter, or field index is malformed.
	ErrInvalidRule = errors.Invalid("policy.sql.invalid_rule", "invalid policy rule")

	// ErrUnsupportedPolicy means the Casbin section or policy type is not
	// represented by the neutral authz_rules schema.
	ErrUnsupportedPolicy = errors.Invalid("policy.sql.unsupported_policy", "unsupported policy rule type")

	// ErrCorrupt means a stored authz_rules row is malformed or cannot be
	// represented by the loaded Casbin model.
	ErrCorrupt = errors.Internal("policy.sql.corrupt", "policy rule row is corrupt")

	// ErrExists means an identical rule already exists.
	ErrExists = errors.Conflict("policy.sql.exists", "policy rule already exists")

	// ErrStore means a policy store operation failed for a backend reason.
	ErrStore = errors.Unavailable("policy.sql.store_failed", "policy store operation failed")
)

// Options configures a Store.
type Options struct {
	// Dialect selects the SQL placeholder syntax. Empty defaults to SQLite.
	// "sqlite3", "postgresql", and "pgx" are accepted aliases.
	Dialect Dialect
}

// Record is one neutral authz_rules row. Grant rows populate Subject, Object,
// Action, and Effect ("allow" or "deny"). Role rows populate Subject and
// Object (the assigned role) and leave Action and Effect empty.
type Record struct {
	Kind    Kind
	Subject string
	Object  string
	Action  string
	Effect  string
}

// Filter selects authz_rules rows for List. Empty fields are wildcards.
type Filter struct {
	Kind    Kind
	Subject string
	Object  string
	Action  string
	Effect  string
}

// Store is a database-backed policy.Adapter over authz_rules. It is safe for
// concurrent use and never owns or closes the supplied *sql.DB.
type Store struct {
	db      *sql.DB
	dialect Dialect
}

// ParseDialect normalizes a configured driver or dialect name into a supported
// Dialect. Empty defaults to SQLite. Unknown names return ErrInvalidConfig.
func ParseDialect(raw string) (Dialect, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "sqlite", "sqlite3":
		return SQLite, nil
	case "postgres", "postgresql", "pgx":
		return Postgres, nil
	default:
		return "", ErrInvalidConfig.With("field", "sql.dialect")
	}
}

// New returns a Store over db. It performs no I/O and does not verify that the
// authz_rules table exists; run the migration first.
func New(db *sql.DB, opts Options) (*Store, error) {
	if db == nil {
		return nil, ErrInvalidConfig.With("field", "db")
	}

	dialect, err := ParseDialect(string(opts.Dialect))
	if err != nil {
		return nil, err
	}

	return &Store{db: db, dialect: dialect}, nil
}

// List returns stored rules matching filter in deterministic order. Malformed
// rows return ErrCorrupt.
func (s *Store) List(ctx context.Context, filter Filter) ([]Record, error) {
	if filter.Kind != "" && filter.Kind != KindGrant && filter.Kind != KindRole {
		return nil, ErrInvalidRule.With("field", "filter.kind")
	}

	var (
		conditions []string
		args       []any
	)

	add := func(column, value string) {
		if value == "" {
			return
		}

		conditions = append(conditions, column+" = ?")
		args = append(args, value)
	}

	add("kind", string(filter.Kind))
	add("subject", filter.Subject)
	add("object", filter.Object)
	add("action", filter.Action)
	add("effect", filter.Effect)

	query := "SELECT kind, subject, object, action, effect FROM authz_rules"
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}

	query += " ORDER BY kind, subject, object, action, effect"

	rows, err := s.db.QueryContext(ctx, s.bind(query), args...)
	if err != nil {
		return nil, storeErr("list", err)
	}
	defer func() { _ = rows.Close() }()

	var records []Record

	for rows.Next() {
		var (
			kind    string
			subject string
			object  string
			action  string
			effect  string
		)

		if err := rows.Scan(&kind, &subject, &object, &action, &effect); err != nil {
			return nil, storeErr("scan", err)
		}

		record := Record{
			Kind:    Kind(kind),
			Subject: subject,
			Object:  object,
			Action:  action,
			Effect:  effect,
		}
		if err := validateRecord(record); err != nil {
			return nil, ErrCorrupt.Wrap(err)
		}

		records = append(records, record)
	}

	if err := rows.Err(); err != nil {
		return nil, storeErr("iterate", err)
	}

	return records, nil
}

// LoadPolicy fills the Casbin model with rows read from authz_rules. Repeating
// the call reloads the current stored state.
func (s *Store) LoadPolicy(model policy.Model) error {
	if model == nil {
		return ErrInvalidConfig.With("field", "model")
	}

	records, err := s.List(context.Background(), Filter{})
	if err != nil {
		return err
	}

	for _, record := range records {
		sec, ptype, rule, err := recordToPolicy(record, model)
		if err != nil {
			return err
		}

		has, err := model.HasPolicyEx(sec, ptype, rule)
		if err != nil {
			return ErrInvalidConfig.Wrap(fmt.Errorf("policy/sql load policy: %w", err))
		}

		if has {
			continue
		}

		if err := model.AddPolicy(sec, ptype, rule); err != nil {
			return ErrInvalidConfig.Wrap(fmt.Errorf("policy/sql load policy: %w", err))
		}
	}

	return nil
}

// SavePolicy replaces every stored rule with the policies currently in model
// inside one transaction. Validation runs before the transaction mutates the
// table, so malformed input or a mid-write failure leaves the store intact.
func (s *Store) SavePolicy(model policy.Model) error {
	records, err := recordsFromModel(model)
	if err != nil {
		return err
	}

	ctx := context.Background()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return storeErr("begin save", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, "DELETE FROM authz_rules"); err != nil {
		return storeErr("clear save", err)
	}

	insert := s.bind("INSERT INTO authz_rules (kind, subject, object, action, effect) VALUES (?, ?, ?, ?, ?)")

	for _, record := range records {
		_, err := tx.ExecContext(ctx, insert,
			string(record.Kind), record.Subject, record.Object, record.Action, record.Effect,
		)
		if err != nil {
			if isUniqueViolation(err) {
				return ErrExists
			}

			return storeErr("save", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return storeErr("commit save", err)
	}

	return nil
}

// AddPolicy inserts one Casbin policy or grouping row as a neutral rule. An
// identical stored rule returns ErrExists.
func (s *Store) AddPolicy(sec, ptype string, rule []string) error {
	record, err := requestToRecord(sec, ptype, rule)
	if err != nil {
		return err
	}

	_, err = s.db.ExecContext(
		context.Background(),
		s.bind("INSERT INTO authz_rules (kind, subject, object, action, effect) VALUES (?, ?, ?, ?, ?)"),
		string(record.Kind), record.Subject, record.Object, record.Action, record.Effect,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrExists
		}

		return storeErr("add", err)
	}

	return nil
}

// RemovePolicy removes the exact stored rule matching the Casbin row. Missing
// rules are not an error.
func (s *Store) RemovePolicy(sec, ptype string, rule []string) error {
	record, err := requestToRecord(sec, ptype, rule)
	if err != nil {
		return err
	}

	_, err = s.db.ExecContext(
		context.Background(),
		s.bind("DELETE FROM authz_rules WHERE kind = ? AND subject = ? AND object = ? AND action = ? AND effect = ?"),
		string(record.Kind), record.Subject, record.Object, record.Action, record.Effect,
	)
	if err != nil {
		return storeErr("remove", err)
	}

	return nil
}

// RemoveFilteredPolicy removes rows for the Casbin section whose fields
// starting at fieldIndex match every non-empty filter value. Empty values are
// wildcards.
func (s *Store) RemoveFilteredPolicy(sec, ptype string, fieldIndex int, fieldValues ...string) error {
	kind, columns, err := filterColumns(sec, ptype)
	if err != nil {
		return err
	}

	if fieldIndex < 0 {
		return ErrInvalidRule.With("field", "fieldIndex")
	}

	query := "DELETE FROM authz_rules WHERE kind = ?"
	args := []any{string(kind)}

	for i, value := range fieldValues {
		if value == "" {
			continue
		}

		index := fieldIndex + i
		if index >= len(columns) {
			return ErrInvalidRule.With("field", "fieldValues")
		}

		query += " AND " + columns[index] + " = ?"
		args = append(args, value)
	}

	if _, err := s.db.ExecContext(context.Background(), s.bind(query), args...); err != nil {
		return storeErr("remove filtered", err)
	}

	return nil
}

// MigrationSQL returns the embedded raw up and down SQL migration statements
// for dialect. Generated applications can emit them as an app-owned
// timestamped migration.
func MigrationSQL(dialect Dialect) (string, string, error) {
	normalized, err := ParseDialect(string(dialect))
	if err != nil {
		return "", "", err
	}

	dir := path.Join("migrations", string(normalized))

	up, err := fs.ReadFile(migrationsFS, path.Join(dir, migrationUp))
	if err != nil {
		return "", "", storeErr("read up migration", err)
	}

	down, err := fs.ReadFile(migrationsFS, path.Join(dir, migrationDown))
	if err != nil {
		return "", "", storeErr("read down migration", err)
	}

	return string(up), string(down), nil
}

// Migrate executes the embedded up migration against db. The statements are
// idempotent (CREATE TABLE IF NOT EXISTS), so repeated calls succeed.
func Migrate(ctx context.Context, db *sql.DB, dialect Dialect) error {
	if db == nil {
		return ErrInvalidConfig.With("field", "db")
	}

	up, _, err := MigrationSQL(dialect)
	if err != nil {
		return err
	}

	if _, err := db.ExecContext(ctx, up); err != nil {
		return storeErr("migrate", err)
	}

	return nil
}

func recordsFromModel(model policy.Model) ([]Record, error) {
	if model == nil {
		return nil, ErrInvalidConfig.With("field", "model")
	}

	var records []Record

	for _, sec := range []string{"p", "g"} {
		ptypes := make([]string, 0, len(model[sec]))
		for ptype := range model[sec] {
			ptypes = append(ptypes, ptype)
		}

		sort.Strings(ptypes)

		for _, ptype := range ptypes {
			ast := model[sec][ptype]
			if ast == nil {
				continue
			}

			for _, rule := range ast.Policy {
				record, err := requestToRecord(sec, ptype, rule)
				if err != nil {
					return nil, err
				}

				records = append(records, record)
			}
		}
	}

	return records, nil
}

func requestToRecord(sec, ptype string, rule []string) (Record, error) {
	isGrant := sec == "p" && ptype == "p"
	isRole := sec == "g" && ptype == "g"
	if !isGrant && !isRole {
		return Record{}, ErrUnsupportedPolicy
	}

	var record Record

	if isGrant {
		if len(rule) != 3 && len(rule) != 4 {
			return Record{}, ErrInvalidRule.With("field", "rule")
		}

		record = Record{
			Kind:    KindGrant,
			Subject: rule[0],
			Object:  rule[1],
			Action:  rule[2],
			Effect:  EffectAllow,
		}
		if len(rule) == 4 {
			record.Effect = rule[3]
		}
	} else {
		if len(rule) != 2 {
			return Record{}, ErrInvalidRule.With("field", "rule")
		}

		record = Record{
			Kind:    KindRole,
			Subject: rule[0],
			Object:  rule[1],
		}
	}

	if err := validateRecord(record); err != nil {
		return Record{}, ErrInvalidRule.With("field", "rule").Wrap(err)
	}

	return record, nil
}

func validateRecord(record Record) error {
	if record.Kind != KindGrant && record.Kind != KindRole {
		return fmt.Errorf("policy/sql: kind must be grant or role")
	}

	if strings.TrimSpace(record.Subject) == "" {
		return fmt.Errorf("policy/sql: subject is required")
	}

	if strings.TrimSpace(record.Object) == "" {
		return fmt.Errorf("policy/sql: object is required")
	}

	switch record.Kind {
	case KindGrant:
		if strings.TrimSpace(record.Action) == "" {
			return fmt.Errorf("policy/sql: grant action is required")
		}

		if record.Effect != EffectAllow && record.Effect != EffectDeny {
			return fmt.Errorf("policy/sql: grant effect must be allow or deny")
		}
	case KindRole:
		if record.Action != "" || record.Effect != "" {
			return fmt.Errorf("policy/sql: role assignment action and effect must be empty")
		}
	}

	return nil
}

func recordToPolicy(record Record, model policy.Model) (string, string, []string, error) {
	if err := validateRecord(record); err != nil {
		return "", "", nil, ErrCorrupt.Wrap(err)
	}

	if record.Kind == KindRole {
		ast, err := model.GetAssertion("g", "g")
		if err != nil {
			return "", "", nil, ErrInvalidConfig.Wrap(fmt.Errorf("policy/sql load role rule: %w", err))
		}

		if len(ast.Tokens) != 2 {
			return "", "", nil, ErrInvalidConfig.With("field", "model.role_definition")
		}

		return "g", "g", []string{record.Subject, record.Object}, nil
	}

	ast, err := model.GetAssertion("p", "p")
	if err != nil {
		return "", "", nil, ErrInvalidConfig.Wrap(fmt.Errorf("policy/sql load grant rule: %w", err))
	}

	switch len(ast.Tokens) {
	case 3:
		if record.Effect != EffectAllow {
			return "", "", nil, ErrCorrupt.Wrap(fmt.Errorf("policy/sql: deny effect requires a four-field policy definition"))
		}

		return "p", "p", []string{record.Subject, record.Object, record.Action}, nil
	case 4:
		return "p", "p", []string{record.Subject, record.Object, record.Action, record.Effect}, nil
	default:
		return "", "", nil, ErrInvalidConfig.With("field", "model.policy_definition")
	}
}

func filterColumns(sec, ptype string) (Kind, []string, error) {
	switch {
	case sec == "p" && ptype == "p":
		return KindGrant, []string{"subject", "object", "action", "effect"}, nil
	case sec == "g" && ptype == "g":
		return KindRole, []string{"subject", "object"}, nil
	default:
		return "", nil, ErrUnsupportedPolicy
	}
}

func (s *Store) bind(query string) string {
	if s.dialect != Postgres {
		return query
	}

	var out strings.Builder

	out.Grow(len(query) + 8)

	index := 0

	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			index++
			out.WriteByte('$')
			out.WriteString(strconv.Itoa(index))

			continue
		}

		out.WriteByte(query[i])
	}

	return out.String()
}

func isUniqueViolation(err error) bool {
	message := strings.ToLower(err.Error())

	return strings.Contains(message, "unique constraint") ||
		strings.Contains(message, "duplicate key") ||
		strings.Contains(message, "23505")
}

func storeErr(operation string, err error) error {
	return ErrStore.Wrap(fmt.Errorf("policy/sql %s: %w", operation, err))
}

var _ policy.Adapter = (*Store)(nil)
