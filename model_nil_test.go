package bun

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/uptrace/bun/dialect"
	"github.com/uptrace/bun/schema"
)

type modelNilTestDialect struct {
	issue1237TestDialect
}

func newModelNilTestDialect() *modelNilTestDialect {
	d := new(modelNilTestDialect)
	d.tables = schema.NewTables(d)
	return d
}

func (d *modelNilTestDialect) Name() dialect.Name { return dialect.PG }

type valueScanner struct {
	ptr *string
}

func (s valueScanner) Scan(src any) error {
	if s.ptr != nil && src != nil {
		*s.ptr = "scanned"
	}
	return nil
}

func TestScanModelIsNil(t *testing.T) {
	var nilIntPtr *int
	var nilStrPtr *string
	val := 1
	nonNilIntPtr := &val
	var typedNilScanner *sql.NullString
	var s string

	tests := []struct {
		name string
		dest []any
		want bool
	}{
		{name: "empty", dest: nil, want: false},
		{name: "untyped nil", dest: []any{nil}, want: false},
		{name: "value scanner", dest: []any{valueScanner{ptr: &s}}, want: false},
		{name: "typed nil pointer", dest: []any{(*int)(nil)}, want: false},
		{name: "typed nil scanner pointer", dest: []any{typedNilScanner}, want: false},
		{name: "pointer to value", dest: []any{&val}, want: false},
		{name: "pointer to non-nil pointer", dest: []any{&nonNilIntPtr}, want: false},
		{name: "pointer to nil pointer", dest: []any{&nilIntPtr}, want: true},
		{name: "all pointers to nil pointers", dest: []any{&nilIntPtr, &nilStrPtr}, want: true},
		{name: "mixed nil and non-nil pointers", dest: []any{&nilIntPtr, &nonNilIntPtr}, want: false},
		{name: "nil ptr followed by untyped nil", dest: []any{&nilIntPtr, nil}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newScanModel(nil, tt.dest)
			require.NotPanics(t, func() {
				require.Equal(t, tt.want, m.isNil())
			})
		})
	}
}

func TestNewModelRejectsInvalidScanDest(t *testing.T) {
	db := NewDB(nil, newModelNilTestDialect())
	val := 1
	var typedNilScanner *sql.NullString
	var s string

	t.Run("typed nil struct pointer rejected in Scan but allowed in Model", func(t *testing.T) {
		_, err := newModel(db, []any{(*hookPtrModel)(nil)})
		require.EqualError(t, err, "bun: Scan(nil *bun.hookPtrModel)")

		m, err := newSingleModel(db, (*hookPtrModel)(nil))
		require.NoError(t, err)
		require.IsType(t, (*structTableModel)(nil), m)
	})

	t.Run("typed nil sql.Scanner rejected at entry", func(t *testing.T) {
		_, err := newModel(db, []any{typedNilScanner})
		require.EqualError(t, err, "bun: Scan(nil *sql.NullString)")
	})

	t.Run("double pointer to nil sql.Scanner accepted", func(t *testing.T) {
		m, err := newModel(db, []any{&typedNilScanner})
		require.NoError(t, err)
		sm, ok := m.(*scanModel)
		require.True(t, ok)
		require.True(t, sm.isNil())
	})

	t.Run("value receiver sql.Scanner accepted", func(t *testing.T) {
		m, err := newModel(db, []any{valueScanner{ptr: &s}})
		require.NoError(t, err)
		sm, ok := m.(*scanModel)
		require.True(t, ok)
		require.False(t, sm.isNil())
	})

	t.Run("multi-dest rejects trailing nil", func(t *testing.T) {
		_, err := newModel(db, []any{&val, nil})
		require.EqualError(t, err, "bun: Scan(non-pointer <nil>)")
	})

	t.Run("multi-dest rejects typed nil pointer", func(t *testing.T) {
		_, err := newModel(db, []any{&val, (*int)(nil)})
		require.EqualError(t, err, "bun: Scan(nil *int)")
	})

	t.Run("multi-dest rejects non-pointer after scalar pointer", func(t *testing.T) {
		_, err := newModel(db, []any{&val, 42})
		require.EqualError(t, err, "bun: Scan(non-pointer int)")
	})

	t.Run("multi-dest accepts value receiver sql.Scanner", func(t *testing.T) {
		m, err := newModel(db, []any{&val, valueScanner{ptr: &s}})
		require.NoError(t, err)
		sm, ok := m.(*scanModel)
		require.True(t, ok)
		require.False(t, sm.isNil())
	})
}

type hookPtrModel struct {
	BaseModel `bun:"table:hook_ptr_models"`

	ID        int64      `bun:",pk"`
	Name      string
	DeletedAt *time.Time `bun:",soft_delete,nullzero"`

	beforeAppendCalled bool
	beforeScanCalled   bool
}

var (
	_ schema.BeforeAppendModelHook = (*hookPtrModel)(nil)
	_ schema.BeforeScanRowHook     = (*hookPtrModel)(nil)
)

func (m *hookPtrModel) BeforeAppendModel(_ context.Context, _ Query) error {
	m.beforeAppendCalled = true
	return nil
}

func (m *hookPtrModel) BeforeScanRow(_ context.Context) error {
	m.beforeScanCalled = true
	return nil
}

func TestStructTableModelDoublePointer(t *testing.T) {
	db := NewDB(nil, newModelNilTestDialect())
	ctx := context.Background()

	t.Run("non-nil double pointer dereferences eagerly", func(t *testing.T) {
		existing := &hookPtrModel{ID: 7, Name: "alice"}
		preserved := existing

		m, err := newSingleModel(db, &existing)
		require.NoError(t, err)
		sm, ok := m.(*structTableModel)
		require.True(t, ok)
		require.False(t, sm.isNil())

		// Scanning a NULL column must not panic on an un-dereferenced pointer.
		require.NoError(t, sm.ScanColumn("name", nil))
		require.Same(t, preserved, existing)

		// Hooks work on the dereferenced struct.
		require.NoError(t, sm.BeforeAppendModel(ctx, nil))
		require.True(t, existing.beforeAppendCalled)
		require.NoError(t, sm.BeforeScanRow(ctx))
		require.True(t, existing.beforeScanCalled)

		// Named args, soft delete, and WherePK work on the dereferenced struct.
		b, ok := sm.AppendNamedArg(db.QueryGen(), nil, "id")
		require.True(t, ok)
		require.Equal(t, "7", string(b))

		now := time.Now().UTC()
		require.NoError(t, sm.updateSoftDeleteField(now))
		require.NotNil(t, existing.DeletedAt)

		q, err := db.NewUpdate().Model(&existing).Column("name").WherePK().AppendQuery(db.QueryGen(), nil)
		require.NoError(t, err)
		require.Contains(t, string(q), `"id" = 7`)
	})

	t.Run("nil double pointer handles hooks and queries without panicking", func(t *testing.T) {
		var model *hookPtrModel
		m, err := newSingleModel(db, &model)
		require.NoError(t, err)
		sm, ok := m.(*structTableModel)
		require.True(t, ok)
		require.True(t, sm.isNil())

		// BeforeAppendModel, updateSoftDeleteField, AppendNamedArg skip safely.
		require.NoError(t, sm.BeforeAppendModel(ctx, nil))
		require.Nil(t, model)
		require.NoError(t, sm.updateSoftDeleteField(time.Now().UTC()))
		require.Nil(t, model)
		_, ok = sm.AppendNamedArg(db.QueryGen(), nil, "id")
		require.False(t, ok)

		// Update with SET and explicit WHERE works like Model((*T)(nil)).
		q, err := db.NewUpdate().Model(&model).Set("name = ?", "bob").Where("id = 1").
			AppendQuery(db.QueryGen(), nil)
		require.NoError(t, err)
		require.Contains(t, string(q), `SET name = 'bob'`)

		// WherePK, Insert, and Values return errNilModel instead of panicking.
		_, err = db.NewUpdate().Model(&model).Set("name = ?", "bob").WherePK().
			AppendQuery(db.QueryGen(), nil)
		require.ErrorIs(t, err, errNilModel)

		_, err = db.NewInsert().Model(&model).AppendQuery(db.QueryGen(), nil)
		require.ErrorIs(t, err, errNilModel)

		_, err = db.NewValues(&model).AppendQuery(db.QueryGen(), nil)
		require.ErrorIs(t, err, errNilModel)

		// BeforeScanRow initializes the nil pointer and runs the hook.
		require.NoError(t, sm.BeforeScanRow(ctx))
		require.NotNil(t, model)
		require.True(t, model.beforeScanCalled)
		require.False(t, sm.isNil())
	})
}
