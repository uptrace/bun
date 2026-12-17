package migrate

import (
	"testing"

	"github.com/uptrace/bun/migrate/sqlschema"
)

func TestDiffRenameColumnWithoutPrimaryKey(t *testing.T) {
	current := sqlschema.BaseDatabase{Tables: []sqlschema.Table{
		&sqlschema.BaseTable{Name: "bun_nopk_t", Columns: []sqlschema.Column{
			&sqlschema.BaseColumn{Name: "old_label", SQLType: "varchar"},
		}},
	}}
	target := sqlschema.BaseDatabase{Tables: []sqlschema.Table{
		&sqlschema.BaseTable{Name: "bun_nopk_t", Columns: []sqlschema.Column{
			&sqlschema.BaseColumn{Name: "new_label", SQLType: "varchar"},
		}},
	}}

	changes := diff(current, target)
	if len(changes.operations) != 1 {
		t.Fatalf("expected exactly one operation, got %d: %#v",
			len(changes.operations), changes.operations)
	}

	op, ok := changes.operations[0].(*RenameColumnOp)
	if !ok {
		t.Fatalf("expected RenameColumnOp, got %T", changes.operations[0])
	}
	if op.TableName != "bun_nopk_t" || op.OldName != "old_label" || op.NewName != "new_label" {
		t.Fatalf("unexpected RenameColumnOp: %+v", op)
	}
}
