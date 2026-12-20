package schema

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestScanInterfaceCopiesBytes(t *testing.T) {
	type row struct {
		Value any
	}
	table := NewTables(newNopDialect()).Get(reflect.TypeFor[row]())
	field := table.FieldMap["value"]

	var first, second row
	buf := []byte("first")
	require.NoError(t, field.ScanValue(reflect.ValueOf(&first).Elem(), buf))

	// Drivers may reuse the same buffer for the next row.
	copy(buf, "other")
	require.NoError(t, field.ScanValue(reflect.ValueOf(&second).Elem(), buf))
	require.Equal(t, []byte("first"), first.Value)
	require.Equal(t, []byte("other"), second.Value)
}
