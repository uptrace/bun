package pgdialect

import (
	"strings"
	"testing"

	"github.com/uptrace/bun/migrate"
	"github.com/uptrace/bun/migrate/sqlschema"
	"github.com/uptrace/bun/schema"
)

// ADD COLUMN has to carry the column's nullability. Without NOT NULL, PostgreSQL creates the
// column nullable and later inserts that the constraint should reject succeed.
func TestAddColumnCarriesNotNull(t *testing.T) {
	gen := schema.NewQueryGen(New())
	m := &migrator{}

	b, err := m.addColumn(gen, []byte(`ALTER TABLE "items" `), &migrate.AddColumnOp{
		TableName:  "items",
		ColumnName: "qty",
		Column: &sqlschema.BaseColumn{
			Name:         "qty",
			SQLType:      "integer",
			DefaultValue: "0",
			IsNullable:   false,
		},
	})
	if err != nil {
		t.Fatalf("addColumn: %v", err)
	}
	if got, want := strings.TrimSpace(string(b)), `ALTER TABLE "items" ADD COLUMN "qty" integer NOT NULL DEFAULT 0`; got != want {
		t.Errorf("addColumn:\n got %s\nwant %s", got, want)
	}
}

// A column added as nullable stays nullable: the constraint must not be added everywhere.
func TestAddColumnKeepsNullableColumnsNullable(t *testing.T) {
	gen := schema.NewQueryGen(New())
	m := &migrator{}

	b, err := m.addColumn(gen, []byte(`ALTER TABLE "items" `), &migrate.AddColumnOp{
		TableName:  "items",
		ColumnName: "note",
		Column: &sqlschema.BaseColumn{
			Name:       "note",
			SQLType:    "text",
			IsNullable: true,
		},
	})
	if err != nil {
		t.Fatalf("addColumn: %v", err)
	}
	if got, want := string(b), `ALTER TABLE "items" ADD COLUMN "note" text`; got != want {
		t.Errorf("addColumn:\n got %s\nwant %s", got, want)
	}
}
