package schema

import (
	"database/sql"
	"encoding/json"
	"net"
	"net/netip"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestScanNullIntoPointer(t *testing.T) {
	for _, value := range []any{
		"hello",
		true,
		int64(42),
		uint64(42),
		1.5,
		time.Unix(0, 0),
		[]byte("hello"),
		json.RawMessage(`{"a":1}`),
		[]string{"hello"},
		map[string]int{"a": 1},
		jsonPayload{A: 1},
		sql.NullString{String: "hello", Valid: true},
		net.IPv4(127, 0, 0, 1),
		netip.MustParseAddr("127.0.0.1"),
	} {
		typ := reflect.TypeOf(value)

		t.Run(typ.String(), func(t *testing.T) {
			old := reflect.New(typ)
			old.Elem().Set(reflect.ValueOf(value))

			// A NULL must become a nil pointer whether or not the destination
			// already holds a value.
			dest := reflect.New(old.Type()).Elem()
			scan := Scanner(dest.Type())
			require.NoError(t, scan(dest, nil))
			require.True(t, dest.IsNil())

			dest.Set(old)
			require.NoError(t, scan(dest, nil))
			require.True(t, dest.IsNil())

			// The value the pointer used to refer to belongs to the caller.
			require.Equal(t, value, old.Elem().Interface())
		})
	}
}
