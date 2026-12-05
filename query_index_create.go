package bun

import (
	"context"
	"database/sql"

	"github.com/uptrace/bun/dialect/feature"
	"github.com/uptrace/bun/internal"
	"github.com/uptrace/bun/schema"
)

// CreateIndexQuery builds CREATE INDEX statements.
//
// The table comes from Model (or Table), the index name from Index, and the
// indexed columns from Column or ColumnExpr. Examples with the SQL they
// generate on PostgreSQL:
//
//	db.NewCreateIndex().
//		Model((*Book)(nil)).
//		Index("books_title_idx").
//		Column("title")
//	// CREATE INDEX "books_title_idx" ON "books" ("title")
//
//	db.NewCreateIndex().
//		Model((*Book)(nil)).
//		Unique().
//		IfNotExists().
//		Index("books_author_id_title_idx").
//		Column("author_id", "title")
//	// CREATE UNIQUE INDEX IF NOT EXISTS "books_author_id_title_idx" ON "books" ("author_id", "title")
//
//	db.NewCreateIndex().
//		Model((*Book)(nil)).
//		Index("books_live_author_id_idx").
//		Column("author_id").
//		Where("deleted_at IS NULL")
//	// CREATE INDEX "books_live_author_id_idx" ON "books" ("author_id") WHERE (deleted_at IS NULL)
//
//	db.NewCreateIndex().
//		Model((*Book)(nil)).
//		Index("books_lower_title_idx").
//		ColumnExpr("lower(?)", bun.Ident("title")).
//		Include("author_id")
//	// CREATE INDEX "books_lower_title_idx" ON "books" (lower("title")) INCLUDE ("author_id")
//
//	db.NewCreateIndex().
//		Model((*Book)(nil)).
//		Concurrently().
//		Index("books_tags_idx").
//		Using("GIN").
//		Column("tags")
//	// CREATE INDEX CONCURRENTLY "books_tags_idx" ON "books" USING GIN ("tags")
type CreateIndexQuery struct {
	whereBaseQuery

	unique       bool
	fulltext     bool
	spatial      bool
	concurrently bool
	ifNotExists  bool

	index   schema.QueryWithArgs
	using   schema.QueryWithArgs
	include []schema.QueryWithArgs
	comment string
}

var _ Query = (*CreateIndexQuery)(nil)

// NewCreateIndexQuery returns a CreateIndexQuery tied to the provided DB.
func NewCreateIndexQuery(db *DB) *CreateIndexQuery {
	q := &CreateIndexQuery{
		whereBaseQuery: whereBaseQuery{
			baseQuery: baseQuery{
				db: db,
			},
		},
	}
	return q
}

// Conn sets the database connection for this query.
func (q *CreateIndexQuery) Conn(db IConn) *CreateIndexQuery {
	q.setConn(db)
	return q
}

// Model sets the model whose table the index is created on.
// It does not add any columns to the index: use Column, ColumnExpr or ExcludeColumn.
func (q *CreateIndexQuery) Model(model any) *CreateIndexQuery {
	q.setModel(model)
	return q
}

// Err sets an error on the query, causing subsequent operations to fail.
func (q *CreateIndexQuery) Err(err error) *CreateIndexQuery {
	q.setErr(err)
	return q
}

// Unique generates CREATE UNIQUE INDEX.
func (q *CreateIndexQuery) Unique() *CreateIndexQuery {
	q.unique = true
	return q
}

// Concurrently adds CONCURRENTLY, which builds the index without locking
// out writes on the table. It is PostgreSQL syntax and cannot run inside a
// transaction; the keyword is emitted for every dialect.
func (q *CreateIndexQuery) Concurrently() *CreateIndexQuery {
	q.concurrently = true
	return q
}

// IfNotExists adds IF NOT EXISTS on dialects that support it
// (PostgreSQL, SQLite and MariaDB). It is omitted on MySQL, MSSQL and Oracle.
func (q *CreateIndexQuery) IfNotExists() *CreateIndexQuery {
	q.ifNotExists = true
	return q
}

//------------------------------------------------------------------------------

// Index sets the index name. The name is quoted as an identifier.
func (q *CreateIndexQuery) Index(query string) *CreateIndexQuery {
	q.index = schema.UnsafeIdent(query)
	return q
}

// IndexExpr sets the index name as a raw SQL expression with optional arguments.
// Unlike Index, the expression is not quoted.
func (q *CreateIndexQuery) IndexExpr(query string, args ...any) *CreateIndexQuery {
	q.index = schema.SafeQuery(query, args)
	return q
}

//------------------------------------------------------------------------------

// Table sets the table to create the index on, for queries without a model.
// Only one table is used in the ON clause: ModelTableExpr and Model take
// precedence, then the first table added here; any other tables are ignored.
func (q *CreateIndexQuery) Table(tables ...string) *CreateIndexQuery {
	for _, table := range tables {
		q.addTable(schema.UnsafeIdent(table))
	}
	return q
}

// TableExpr is like Table, but takes a raw SQL expression with optional arguments,
// for example a schema-qualified table name.
func (q *CreateIndexQuery) TableExpr(query string, args ...any) *CreateIndexQuery {
	q.addTable(schema.SafeQuery(query, args))
	return q
}

// ModelTableExpr overrides the table name derived from the model.
func (q *CreateIndexQuery) ModelTableExpr(query string, args ...any) *CreateIndexQuery {
	q.modelTableName = schema.SafeQuery(query, args)
	return q
}

// Using adds a USING clause that selects the index method,
// for example "GIN", "GIST" or "BRIN" on PostgreSQL.
func (q *CreateIndexQuery) Using(query string, args ...any) *CreateIndexQuery {
	q.using = schema.SafeQuery(query, args)
	return q
}

//------------------------------------------------------------------------------

// Column adds columns to the index key. The names are quoted as identifiers.
func (q *CreateIndexQuery) Column(columns ...string) *CreateIndexQuery {
	for _, column := range columns {
		q.addColumn(schema.UnsafeIdent(column))
	}
	return q
}

// ColumnExpr adds a raw SQL expression with optional arguments to the index key,
// for example ColumnExpr("lower(?)", bun.Ident("email")) for an expression index.
func (q *CreateIndexQuery) ColumnExpr(query string, args ...any) *CreateIndexQuery {
	q.addColumn(schema.SafeQuery(query, args))
	return q
}

// ExcludeColumn removes columns from the index key. It requires a Model.
// If no columns were added yet, it starts from all model columns, so the index
// covers every model column except the excluded ones. ExcludeColumn("*") removes
// all columns. An unknown column sets an error on the query.
func (q *CreateIndexQuery) ExcludeColumn(columns ...string) *CreateIndexQuery {
	q.excludeColumn(columns)
	return q
}

//------------------------------------------------------------------------------

// Include adds non-key columns to an INCLUDE (...) clause, which makes a covering index.
// INCLUDE is supported by PostgreSQL 11+ and MSSQL; bun emits it for every dialect.
func (q *CreateIndexQuery) Include(columns ...string) *CreateIndexQuery {
	for _, column := range columns {
		q.include = append(q.include, schema.UnsafeIdent(column))
	}
	return q
}

// IncludeExpr adds a raw SQL expression with optional arguments to the INCLUDE (...) clause.
func (q *CreateIndexQuery) IncludeExpr(query string, args ...any) *CreateIndexQuery {
	q.include = append(q.include, schema.SafeQuery(query, args))
	return q
}

//------------------------------------------------------------------------------

// Where adds a condition combined with AND to the WHERE clause, which makes a
// partial index. Partial indexes are supported by PostgreSQL, SQLite and MSSQL
// (filtered indexes), but not by MySQL.
func (q *CreateIndexQuery) Where(query string, args ...any) *CreateIndexQuery {
	q.addWhere(schema.SafeQueryWithSep(query, args, " AND "))
	return q
}

// WhereOr adds a condition combined with OR to the WHERE clause of a partial index.
func (q *CreateIndexQuery) WhereOr(query string, args ...any) *CreateIndexQuery {
	q.addWhere(schema.SafeQueryWithSep(query, args, " OR "))
	return q
}

//------------------------------------------------------------------------------

// Comment adds a comment to the query, wrapped by /* ... */.
func (q *CreateIndexQuery) Comment(comment string) *CreateIndexQuery {
	q.comment = comment
	return q
}

//------------------------------------------------------------------------------

// Operation returns the query operation name ("CREATE INDEX").
func (q *CreateIndexQuery) Operation() string {
	return "CREATE INDEX"
}

// AppendQuery appends the generated CREATE INDEX statement to b.
func (q *CreateIndexQuery) AppendQuery(gen schema.QueryGen, b []byte) (_ []byte, err error) {
	if q.err != nil {
		return nil, q.err
	}

	b = appendComment(b, q.comment)

	b = append(b, "CREATE "...)

	if q.unique {
		b = append(b, "UNIQUE "...)
	}
	if q.fulltext {
		b = append(b, "FULLTEXT "...)
	}
	if q.spatial {
		b = append(b, "SPATIAL "...)
	}

	b = append(b, "INDEX "...)

	if q.concurrently {
		b = append(b, "CONCURRENTLY "...)
	}
	if q.ifNotExists && gen.HasFeature(feature.CreateIndexIfNotExists) {
		b = append(b, "IF NOT EXISTS "...)
	}

	b, err = q.index.AppendQuery(gen, b)
	if err != nil {
		return nil, err
	}

	b = append(b, " ON "...)
	b, err = q.appendFirstTable(gen, b)
	if err != nil {
		return nil, err
	}

	if !q.using.IsZero() {
		b = append(b, " USING "...)
		b, err = q.using.AppendQuery(gen, b)
		if err != nil {
			return nil, err
		}
	}

	b = append(b, " ("...)
	for i, col := range q.columns {
		if i > 0 {
			b = append(b, ", "...)
		}
		b, err = col.AppendQuery(gen, b)
		if err != nil {
			return nil, err
		}
	}
	b = append(b, ')')

	if len(q.include) > 0 {
		b = append(b, " INCLUDE ("...)
		for i, col := range q.include {
			if i > 0 {
				b = append(b, ", "...)
			}
			b, err = col.AppendQuery(gen, b)
			if err != nil {
				return nil, err
			}
		}
		b = append(b, ')')
	}

	if len(q.where) > 0 {
		b = append(b, " WHERE "...)
		b, err = appendWhere(gen, b, q.where)
		if err != nil {
			return nil, err
		}
	}

	return b, nil
}

//------------------------------------------------------------------------------

// Exec executes the CREATE INDEX statement. dest is not used.
func (q *CreateIndexQuery) Exec(ctx context.Context, dest ...any) (sql.Result, error) {
	// if a comment is propagated via the context, use it
	setCommentFromContext(ctx, q)

	queryBytes, err := q.AppendQuery(q.db.gen, q.db.makeQueryBytes())
	if err != nil {
		return nil, err
	}

	query := internal.String(queryBytes)

	res, err := q.exec(ctx, q, query)
	if err != nil {
		return nil, err
	}

	return res, nil
}
