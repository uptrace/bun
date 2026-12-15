package pgdialect

import (
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestArrayScanNullPointerElems(t *testing.T) {
	t.Run("string", func(t *testing.T) {
		var got []*string
		require.NoError(t, Array(&got).Scan([]byte(`{a,NULL,""}`)))
		require.Len(t, got, 3)
		require.Equal(t, "a", *got[0])
		require.Nil(t, got[1])
		require.Equal(t, "", *got[2])
	})

	t.Run("int64", func(t *testing.T) {
		var got []*int64
		require.NoError(t, Array(&got).Scan([]byte(`{1,NULL}`)))
		require.Len(t, got, 2)
		require.Equal(t, int64(1), *got[0])
		require.Nil(t, got[1])
	})

	t.Run("int", func(t *testing.T) {
		var got []*int
		require.NoError(t, Array(&got).Scan([]byte(`{NULL,2}`)))
		require.Len(t, got, 2)
		require.Nil(t, got[0])
		require.Equal(t, 2, *got[1])
	})

	t.Run("float64", func(t *testing.T) {
		var got []*float64
		require.NoError(t, Array(&got).Scan([]byte(`{1.5,NULL}`)))
		require.Len(t, got, 2)
		require.Equal(t, 1.5, *got[0])
		require.Nil(t, got[1])
	})

	t.Run("bool", func(t *testing.T) {
		var got []*bool
		require.NoError(t, Array(&got).Scan([]byte(`{t,NULL}`)))
		require.Len(t, got, 2)
		require.True(t, *got[0])
		require.Nil(t, got[1])
	})

	t.Run("time", func(t *testing.T) {
		var got []*time.Time
		require.NoError(t, Array(&got).Scan([]byte(`{"2020-01-02 03:04:05+00",NULL}`)))
		require.Len(t, got, 2)
		require.True(t, time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC).Equal(*got[0]))
		require.Nil(t, got[1])
	})

	t.Run("array", func(t *testing.T) {
		a, b := int64(10), int64(20)
		got := [2]*int64{&a, &b}
		require.NoError(t, Array(&got).Scan([]byte(`{NULL,2}`)))
		require.Nil(t, got[0])
		require.Equal(t, int64(2), *got[1])
		require.Equal(t, int64(10), a, "a NULL element must not write through the old pointer")
	})

	t.Run("reused slice", func(t *testing.T) {
		a, b := int64(10), int64(20)
		got := []*int64{&a, &b}
		require.NoError(t, Array(&got).Scan([]byte(`{NULL,2}`)))
		require.Len(t, got, 2)
		require.Nil(t, got[0])
		require.Equal(t, int64(2), *got[1])
		require.Equal(t, int64(10), a, "a NULL element must not write through a reused pointer")
	})
}

func TestArrayScanNullScannerElems(t *testing.T) {
	var strs []sql.NullString
	require.NoError(t, Array(&strs).Scan([]byte(`{a,NULL}`)))
	require.Equal(t, []sql.NullString{{String: "a", Valid: true}, {}}, strs)

	var ints []sql.NullInt64
	require.NoError(t, Array(&ints).Scan([]byte(`{1,NULL}`)))
	require.Equal(t, []sql.NullInt64{{Int64: 1, Valid: true}, {}}, ints)
}
