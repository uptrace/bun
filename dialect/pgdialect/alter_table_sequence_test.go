package pgdialect

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/migrate"
	"github.com/uptrace/bun/migrate/sqlschema"
)

func TestChangeColumnTypeToAutoIncrement(t *testing.T) {
	op := func() *migrate.ChangeColumnTypeOp {
		return &migrate.ChangeColumnTypeOp{
			TableName: "items",
			Column:    "id",
			From:      &sqlschema.BaseColumn{Name: "id", SQLType: "bigint"},
			To:        &sqlschema.BaseColumn{Name: "id", SQLType: "bigint", IsAutoIncrement: true},
		}
	}

	t.Run("sequence starts after the current max value", func(t *testing.T) {
		conn := &stubConn{value: int64(10)}
		m := newStubMigrator(conn)

		b, err := m.AppendSQL(nil, op())
		require.NoError(t, err)

		require.Equal(t, `SELECT COALESCE(MAX("id"), 0) FROM "items"`, conn.query)
		require.True(t, strings.HasPrefix(string(b), "CREATE SEQUENCE items_id_seq START WITH 11 OWNED BY items.id;\n"), string(b))
		require.Contains(t, string(b), `SET DEFAULT nextval('items_id_seq'::regclass)`)
	})

	t.Run("query error is returned", func(t *testing.T) {
		conn := &stubConn{err: errors.New("boom")}
		m := newStubMigrator(conn)

		require.NotPanics(t, func() {
			_, err := m.AppendSQL(nil, op())
			require.ErrorContains(t, err, "boom")
		})
	})
}

func newStubMigrator(conn *stubConn) sqlschema.Migrator {
	d := New()
	db := bun.NewDB(sql.OpenDB(stubConnector{conn}), d)
	return d.NewMigrator(db, "public")
}

// stubConn is a database/sql driver connection that answers every query
// with a single row holding value (or fails with err) and records the query.
type stubConn struct {
	query string
	value driver.Value
	err   error
}

var _ driver.QueryerContext = (*stubConn)(nil)

func (c *stubConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	c.query = query
	if c.err != nil {
		return nil, c.err
	}
	return &stubRows{value: c.value}, nil
}

func (c *stubConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("not implemented") }
func (c *stubConn) Close() error                        { return nil }
func (c *stubConn) Begin() (driver.Tx, error)           { return nil, errors.New("not implemented") }

type stubConnector struct{ conn *stubConn }

func (c stubConnector) Connect(context.Context) (driver.Conn, error) { return c.conn, nil }
func (c stubConnector) Driver() driver.Driver                        { return nil }

type stubRows struct {
	value driver.Value
	done  bool
}

func (r *stubRows) Columns() []string { return []string{"max"} }
func (r *stubRows) Close() error      { return nil }

func (r *stubRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	dest[0] = r.value
	return nil
}
