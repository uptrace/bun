package bun

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/uptrace/bun/dialect"
	"github.com/uptrace/bun/dialect/feature"
	"github.com/uptrace/bun/schema"
)

type ignoreNoRowsTestDialect struct {
	issue1237TestDialect
}

func newIgnoreNoRowsTestDialect() *ignoreNoRowsTestDialect {
	d := new(ignoreNoRowsTestDialect)
	d.tables = schema.NewTables(d)
	return d
}

func (d *ignoreNoRowsTestDialect) Name() dialect.Name { return dialect.PG }

func (d *ignoreNoRowsTestDialect) Features() feature.Feature {
	return feature.Returning |
		feature.InsertReturning |
		feature.DeleteReturning |
		feature.Merge |
		feature.MergeReturning
}

type ignoreNoRowsStubConnector struct {
	queryFn func(ctx context.Context, query string) (driver.Rows, error)
}

func (c *ignoreNoRowsStubConnector) Connect(context.Context) (driver.Conn, error) {
	return &ignoreNoRowsStubConn{queryFn: c.queryFn}, nil
}

func (c *ignoreNoRowsStubConnector) Driver() driver.Driver { return nil }

type ignoreNoRowsStubConn struct {
	queryFn func(ctx context.Context, query string) (driver.Rows, error)
}

func (c *ignoreNoRowsStubConn) Prepare(string) (driver.Stmt, error) { return nil, driver.ErrSkip }
func (c *ignoreNoRowsStubConn) Close() error                        { return nil }
func (c *ignoreNoRowsStubConn) Begin() (driver.Tx, error)           { return nil, driver.ErrSkip }

func (c *ignoreNoRowsStubConn) QueryContext(
	ctx context.Context, query string, _ []driver.NamedValue,
) (driver.Rows, error) {
	return c.queryFn(ctx, query)
}

type ignoreNoRowsStubRows struct {
	cols []string
	data [][]driver.Value
	idx  int
}

func (r *ignoreNoRowsStubRows) Columns() []string { return r.cols }
func (r *ignoreNoRowsStubRows) Close() error      { return nil }

func (r *ignoreNoRowsStubRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.idx])
	r.idx++
	return nil
}

func newIgnoreNoRowsTestDB(
	t *testing.T,
	queryFn func(ctx context.Context, query string) (driver.Rows, error),
) *DB {
	t.Helper()
	sqldb := sql.OpenDB(&ignoreNoRowsStubConnector{queryFn: queryFn})
	t.Cleanup(func() { _ = sqldb.Close() })
	return NewDB(sqldb, newIgnoreNoRowsTestDialect())
}

func TestIgnoreNoRowsSelect(t *testing.T) {
	type User struct {
		ID    int64 `bun:",pk"`
		Phone string
	}

	ctx := context.Background()
	emptyDB := newIgnoreNoRowsTestDB(t, func(context.Context, string) (driver.Rows, error) {
		return &ignoreNoRowsStubRows{cols: []string{"id", "phone"}}, nil
	})

	t.Run("struct dest with nil model", func(t *testing.T) {
		var user User
		err := emptyDB.NewSelect().Model((*User)(nil)).Where("id = ?", 1).IgnoreNoRows().Scan(ctx, &user)
		require.NoError(t, err)
		require.Equal(t, User{}, user)

		err = emptyDB.NewSelect().Model((*User)(nil)).Where("id = ?", 1).Scan(ctx, &user)
		require.ErrorIs(t, err, sql.ErrNoRows)
	})

	t.Run("struct model", func(t *testing.T) {
		var user User
		err := emptyDB.NewSelect().Model(&user).Where("id = ?", 1).IgnoreNoRows().Scan(ctx)
		require.NoError(t, err)
		require.Equal(t, User{}, user)

		userPtr := new(User)
		err = emptyDB.NewSelect().Model(userPtr).Where("id = ?", 1).IgnoreNoRows().Scan(ctx)
		require.NoError(t, err)
		require.NotNil(t, userPtr)
		require.Equal(t, &User{}, userPtr)

		err = emptyDB.NewSelect().Model(&user).Where("id = ?", 1).Scan(ctx)
		require.ErrorIs(t, err, sql.ErrNoRows)
	})

	t.Run("non-nil map dest", func(t *testing.T) {
		users := map[string]any{}
		err := emptyDB.NewSelect().Model((*User)(nil)).Where("id = ?", 1).IgnoreNoRows().Scan(ctx, &users)
		require.NoError(t, err)
		require.NotNil(t, users)
		require.Empty(t, users)

		err = emptyDB.NewSelect().Model((*User)(nil)).Where("id = ?", 1).Scan(ctx, &users)
		require.ErrorIs(t, err, sql.ErrNoRows)
	})

	t.Run("scalar string dest", func(t *testing.T) {
		var phone string
		err := emptyDB.NewSelect().Model((*User)(nil)).Where("id = ?", 1).Column("phone").IgnoreNoRows().Scan(ctx, &phone)
		require.NoError(t, err)
		require.Empty(t, phone)

		phonePtr := new(string)
		err = emptyDB.NewSelect().Model((*User)(nil)).Where("id = ?", 1).Column("phone").IgnoreNoRows().Scan(ctx, phonePtr)
		require.NoError(t, err)
		require.NotNil(t, phonePtr)
		require.Empty(t, *phonePtr)

		err = emptyDB.NewSelect().Model((*User)(nil)).Where("id = ?", 1).Column("phone").Scan(ctx, &phone)
		require.ErrorIs(t, err, sql.ErrNoRows)
	})

	t.Run("exec and scanAndCount", func(t *testing.T) {
		var user User
		res, err := emptyDB.NewSelect().Model((*User)(nil)).Where("id = ?", 1).IgnoreNoRows().Exec(ctx, &user)
		require.NoError(t, err)
		affected, err := res.RowsAffected()
		require.NoError(t, err)
		require.Equal(t, int64(0), affected)

		count, err := emptyDB.NewSelect().Model((*User)(nil)).Where("id = ?", 1).IgnoreNoRows().ScanAndCount(ctx, &user)
		require.NoError(t, err)
		require.Equal(t, int64(0), count)
	})

	t.Run("populated row still scans normally", func(t *testing.T) {
		rowDB := newIgnoreNoRowsTestDB(t, func(context.Context, string) (driver.Rows, error) {
			return &ignoreNoRowsStubRows{
				cols: []string{"id", "phone"},
				data: [][]driver.Value{{int64(1), "13800138000"}},
			}, nil
		})

		var user User
		err := rowDB.NewSelect().Model(&user).Where("id = ?", 1).IgnoreNoRows().Scan(ctx)
		require.NoError(t, err)
		require.Equal(t, User{ID: 1, Phone: "13800138000"}, user)

		users := map[string]any{}
		err = rowDB.NewSelect().Model((*User)(nil)).Where("id = ?", 1).IgnoreNoRows().Scan(ctx, &users)
		require.NoError(t, err)
		require.Equal(t, map[string]any{"id": int64(1), "phone": "13800138000"}, users)
	})

	t.Run("does not suppress non-ErrNoRows errors", func(t *testing.T) {
		sentinel := errors.New("boom")
		errDB := newIgnoreNoRowsTestDB(t, func(context.Context, string) (driver.Rows, error) {
			return nil, sentinel
		})

		var user User
		err := errDB.NewSelect().Model(&user).IgnoreNoRows().Scan(ctx)
		require.ErrorIs(t, err, sentinel)
	})

	t.Run("clone preserves flag independently", func(t *testing.T) {
		base := emptyDB.NewSelect().Model((*User)(nil)).Where("id = ?", 1)
		cloned := base.Clone().IgnoreNoRows()

		var user User
		require.ErrorIs(t, base.Scan(ctx, &user), sql.ErrNoRows)
		require.NoError(t, cloned.Scan(ctx, &user))
		require.NoError(t, cloned.Clone().Scan(ctx, &user))
	})
}

func TestIgnoreNoRowsOtherQueries(t *testing.T) {
	type User struct {
		ID    int64 `bun:",pk"`
		Phone string
	}

	ctx := context.Background()
	emptyDB := newIgnoreNoRowsTestDB(t, func(context.Context, string) (driver.Rows, error) {
		return &ignoreNoRowsStubRows{cols: []string{"id", "phone"}}, nil
	})

	t.Run("RawQuery", func(t *testing.T) {
		var phone string
		err := emptyDB.NewRaw("SELECT phone FROM users WHERE id = 1").Scan(ctx, &phone)
		require.ErrorIs(t, err, sql.ErrNoRows)

		err = emptyDB.NewRaw("SELECT phone FROM users WHERE id = 1").IgnoreNoRows().Scan(ctx, &phone)
		require.NoError(t, err)
		require.Empty(t, phone)

		res, err := emptyDB.NewRaw("SELECT phone FROM users WHERE id = 1").IgnoreNoRows().Exec(ctx, &phone)
		require.NoError(t, err)
		n, err := res.RowsAffected()
		require.NoError(t, err)
		require.Equal(t, int64(0), n)
	})

	t.Run("InsertQuery", func(t *testing.T) {
		user := &User{ID: 1, Phone: "123"}
		err := emptyDB.NewInsert().Model(user).On("CONFLICT DO NOTHING").Returning("*").Scan(ctx)
		require.ErrorIs(t, err, sql.ErrNoRows)

		err = emptyDB.NewInsert().Model(user).On("CONFLICT DO NOTHING").Returning("*").IgnoreNoRows().Scan(ctx)
		require.NoError(t, err)
	})

	t.Run("UpdateQuery", func(t *testing.T) {
		user := &User{ID: 1, Phone: "123"}
		err := emptyDB.NewUpdate().Model(user).WherePK().Returning("*").Scan(ctx)
		require.ErrorIs(t, err, sql.ErrNoRows)

		err = emptyDB.NewUpdate().Model(user).WherePK().Returning("*").IgnoreNoRows().Scan(ctx)
		require.NoError(t, err)
	})

	t.Run("DeleteQuery", func(t *testing.T) {
		user := &User{ID: 1}
		err := emptyDB.NewDelete().Model(user).WherePK().Returning("*").Scan(ctx)
		require.ErrorIs(t, err, sql.ErrNoRows)

		err = emptyDB.NewDelete().Model(user).WherePK().Returning("*").IgnoreNoRows().Scan(ctx)
		require.NoError(t, err)
	})

	t.Run("MergeQuery", func(t *testing.T) {
		user := &User{ID: 1, Phone: "123"}
		var out User
		err := emptyDB.NewMerge().
			Model((*User)(nil)).
			Using("(?)", emptyDB.NewValues(user)).
			On("?TableAlias.id = _data.id").
			WhenUpdate("MATCHED", func(q *UpdateQuery) *UpdateQuery {
				return q.Set("phone = _data.phone")
			}).
			Returning("*").
			Scan(ctx, &out)
		require.ErrorIs(t, err, sql.ErrNoRows)

		err = emptyDB.NewMerge().
			Model((*User)(nil)).
			Using("(?)", emptyDB.NewValues(user)).
			On("?TableAlias.id = _data.id").
			WhenUpdate("MATCHED", func(q *UpdateQuery) *UpdateQuery {
				return q.Set("phone = _data.phone")
			}).
			Returning("*").
			IgnoreNoRows().
			Scan(ctx, &out)
		require.NoError(t, err)
		require.Equal(t, User{}, out)
	})
}
