package bun

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"reflect"
	"time"

	"github.com/uptrace/bun/schema"
)

var errNilModel = errors.New("bun: Model(nil)")

var (
	timeType        = reflect.TypeFor[time.Time]()
	bytesType       = reflect.TypeFor[[]byte]()
	scannerType     = reflect.TypeFor[sql.Scanner]()
	ipNetType       = reflect.TypeFor[net.IPNet]()
	netipAddrType   = reflect.TypeFor[netip.Addr]()
	netipPrefixType = reflect.TypeFor[netip.Prefix]()
)

// Model is implemented by all Bun models.
type Model = schema.Model

type rowScanner interface {
	ScanRow(ctx context.Context, rows *sql.Rows) error
}

// TableModel describes models that map to database tables and support query lifecycle hooks.
type TableModel interface {
	Model

	schema.BeforeAppendModelHook
	schema.BeforeScanRowHook
	schema.AfterScanRowHook
	ScanColumn(column string, src any) error

	Table() *schema.Table
	Relation() *schema.Relation

	join(string) *relationJoin
	getJoin(string) *relationJoin
	getJoins() []relationJoin
	addJoin(relationJoin) *relationJoin
	clone() TableModel

	rootValue() reflect.Value
	parentIndex() []int
	mount(reflect.Value)

	updateSoftDeleteField(time.Time) error
}

func newModel(db *DB, dest []any) (Model, error) {
	if len(dest) == 1 {
		return _newModel(db, dest[0], true)
	}

	values := make([]reflect.Value, len(dest))
	allSlices := true

	for i, el := range dest {
		v := reflect.ValueOf(el)
		if v.Kind() != reflect.Pointer {
			if _, ok := el.(sql.Scanner); ok {
				allSlices = false
				continue
			}
			return nil, fmt.Errorf("bun: Scan(non-pointer %T)", el)
		}
		if v.IsNil() {
			return nil, fmt.Errorf("bun: Scan(nil %T)", el)
		}

		v = v.Elem()
		if v.Kind() != reflect.Slice {
			allSlices = false
			continue
		}

		values[i] = v
	}

	if !allSlices {
		return newScanModel(db, dest), nil
	}

	return newSliceModel(db, dest, values), nil
}

func newSingleModel(db *DB, dest any) (Model, error) {
	return _newModel(db, dest, false)
}

// isSingleValueStruct
func isSingleValueStruct(typ reflect.Type) bool {
	if typ.Kind() != reflect.Struct {
		return false
	}
	if typ == timeType ||
		typ == ipNetType ||
		typ == netipAddrType ||
		typ == netipPrefixType {
		return true
	}
	return reflect.PointerTo(typ).Implements(scannerType)
}

func _newModel(db *DB, dest any, scan bool) (Model, error) {
	switch dest := dest.(type) {
	case nil:
		return nil, errNilModel
	case Model:
		return dest, nil
	case sql.Scanner:
		if !scan {
			return nil, fmt.Errorf("bun: Model(unsupported %T)", dest)
		}
		if v := reflect.ValueOf(dest); v.Kind() == reflect.Pointer && v.IsNil() {
			return nil, fmt.Errorf("bun: Scan(nil %T)", dest)
		}
		return newScanModel(db, []any{dest}), nil
	}

	v := reflect.ValueOf(dest)
	if !v.IsValid() {
		return nil, errNilModel
	}
	if v.Kind() != reflect.Pointer {
		return nil, fmt.Errorf("bun: Model(non-pointer %T)", dest)
	}

	if v.IsNil() {
		typ := v.Type().Elem()
		if !scan && typ.Kind() == reflect.Struct {
			return newStructTableModel(db, dest, db.Table(typ)), nil
		}
		if scan {
			return nil, fmt.Errorf("bun: Scan(nil %T)", dest)
		}
		return nil, fmt.Errorf("bun: Model(nil %s %T)", typ.Kind(), dest)
	}

	v = v.Elem()
	typ := v.Type()

	switch typ {
	case timeType, bytesType:
		return newScanModel(db, []any{dest}), nil
	}

	switch v.Kind() {
	case reflect.Map:
		if err := validMap(typ); err != nil {
			return nil, err
		}
		mapPtr := v.Addr().Interface().(*map[string]any)
		return newMapModel(db, mapPtr), nil
	case reflect.Struct:
		return newStructTableModelValue(db, dest, v), nil
	case reflect.Pointer:
		elemType := v.Type().Elem()
		if elemType.Kind() == reflect.Struct && !isSingleValueStruct(elemType) {
			if !v.IsNil() {
				v = v.Elem()
			}
			return newStructTableModelValue(db, dest, v), nil
		}
	case reflect.Slice:
		switch elemType := sliceElemType(v); elemType.Kind() {
		case reflect.Struct:
			if !isSingleValueStruct(elemType) {
				return newSliceTableModel(db, dest, v, elemType), nil
			}
		case reflect.Map:
			if err := validMap(elemType); err != nil {
				return nil, err
			}
			slicePtr := v.Addr().Interface().(*[]map[string]any)
			return newMapSliceModel(db, slicePtr), nil
		}
		return newSliceModel(db, []any{dest}, []reflect.Value{v}), nil
	}

	if scan {
		return newScanModel(db, []any{dest}), nil
	}

	return nil, fmt.Errorf("bun: Model(unsupported %T)", dest)
}

func newTableModelIndex(
	db *DB,
	table *schema.Table,
	root reflect.Value,
	index []int,
	rel *schema.Relation,
) (TableModel, error) {
	typ := typeByIndex(table.Type, index)

	if typ.Kind() == reflect.Struct {
		return &structTableModel{
			db:    db,
			table: table.Dialect().Tables().Get(typ),
			rel:   rel,

			root:  root,
			index: index,
		}, nil
	}

	if typ.Kind() == reflect.Slice {
		structType := indirectType(typ.Elem())
		if structType.Kind() == reflect.Struct {
			m := sliceTableModel{
				structTableModel: structTableModel{
					db:    db,
					table: table.Dialect().Tables().Get(structType),
					rel:   rel,

					root:  root,
					index: index,
				},
			}
			m.init(typ)
			return &m, nil
		}
	}

	return nil, fmt.Errorf("bun: NewModel(%s)", typ)
}

func validMap(typ reflect.Type) error {
	if typ.Key().Kind() != reflect.String || typ.Elem().Kind() != reflect.Interface {
		return fmt.Errorf("bun: Model(unsupported %s) (expected *map[string]any)",
			typ)
	}
	return nil
}

//------------------------------------------------------------------------------

func isSingleRowModel(m Model) bool {
	switch m.(type) {
	case *mapModel,
		*structTableModel,
		*scanModel:
		return true
	default:
		return false
	}
}

// nilModel is implemented by models whose destination may be a nil pointer
// that should not be treated as "no rows" when an empty result is scanned.
type nilModel interface {
	isNil() bool
}
