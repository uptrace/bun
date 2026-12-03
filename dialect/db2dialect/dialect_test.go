package db2dialect

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"
	"github.com/uptrace/bun/dialect/feature"
)

func TestSelectWithoutTable(t *testing.T) {
	for _, newDialect := range []func() *Dialect{NewLUW, NewZOS, NewIBMi} {
		d := newDialect()
		t.Run(d.Target().String(), func(t *testing.T) {
			db := bun.NewDB(nil, d)
			q := db.NewSelect().ColumnExpr("42")
			if got, want := q.String(), "SELECT 42 FROM SYSIBM.SYSDUMMY1"; got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
			nested := db.NewSelect().TableExpr("(?) AS t", q)
			if got, want := nested.String(), "SELECT * FROM (SELECT 42 FROM SYSIBM.SYSDUMMY1) AS t"; got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}

func TestInsertReturning(t *testing.T) {
	type Item struct {
		bun.BaseModel `bun:"table:items"`
		ID            int64 `bun:",pk,autoincrement"`
		Name          string
	}
	db := bun.NewDB(nil, NewLUW())
	items := []Item{{Name: "generated"}, {ID: 100, Name: "explicit"}}
	q := db.NewInsert().Model(&items)
	want := `SELECT "id" FROM FINAL TABLE (INSERT INTO "items" ("id", "name") VALUES (DEFAULT, 'generated'), (100, 'explicit')) ORDER BY INPUT SEQUENCE`
	if got := q.String(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := q.String(); got != want {
		t.Fatalf("query generation mutated the query: got %q, want %q", got, want)
	}
	explicit := db.NewInsert().Model(&Item{ID: 100, Name: "explicit"})
	want = `INSERT INTO "items" ("id", "name") VALUES (100, 'explicit')`
	if got := explicit.String(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestUnsupportedUpsert(t *testing.T) {
	type Item struct {
		bun.BaseModel `bun:"table:items"`
		ID            int64 `bun:",pk"`
	}
	db := bun.NewDB(nil, NewLUW())

	_, err := db.NewInsert().Model(&Item{ID: 1}).On("CONFLICT DO NOTHING").AppendQuery(db.QueryGen(), nil)
	var unsupported *feature.NotSupportError
	if !errors.As(err, &unsupported) || unsupported.Flag != feature.InsertOnConflict {
		t.Fatalf("expected InsertOnConflict support error, got %v", err)
	}

	if _, err := db.NewInsert().Model(&Item{ID: 1}).Replace().AppendQuery(db.QueryGen(), nil); err == nil {
		t.Fatal("expected REPLACE to be rejected")
	}

	// Ignore is a no-op on dialects without INSERT IGNORE / ON CONFLICT.
	got, err := db.NewInsert().Model(&Item{ID: 1}).Ignore().AppendQuery(db.QueryGen(), nil)
	if err != nil || string(got) != `INSERT INTO "items" ("id") VALUES (1)` {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestAppendBytes(t *testing.T) {
	d := New()
	if got := string(d.AppendBytes(nil, nil)); got != "NULL" {
		t.Fatalf("nil: got %q", got)
	}
	if got := string(d.AppendBytes(nil, []byte{})); got != "BLOB(X'')" {
		t.Fatalf("empty: got %q", got)
	}
	if got := string(d.AppendBytes(nil, []byte{0x00, 0xff})); got != "BLOB(X'00ff')" {
		t.Fatalf("small: got %q", got)
	}
	if got := string(d.AppendBytes(nil, make([]byte, maxHexConstantBytes))); strings.Contains(got, "||") {
		t.Fatal("value at the limit must not be split")
	}

	got := string(d.AppendBytes(nil, make([]byte, 2*maxHexConstantBytes+1)))
	if !strings.HasPrefix(got, "(BLOB(X'") || !strings.HasSuffix(got, "'))") || strings.Count(got, " || ") != 2 {
		t.Fatalf("expected three concatenated chunks, got prefix %q", got[:20])
	}
	for _, part := range strings.Split(strings.Trim(got, "()"), " || ") {
		hexLen := len(strings.TrimSuffix(strings.TrimPrefix(strings.Trim(part, "()"), "BLOB(X'"), "'"))
		if hexLen > 32672 {
			t.Fatalf("chunk has %d hex digits, exceeds Db2 limit", hexLen)
		}
	}
}

func TestMergeReturningUnsupported(t *testing.T) {
	db := bun.NewDB(nil, NewLUW())
	_, err := db.NewMerge().Returning("*").AppendQuery(db.QueryGen(), nil)
	var unsupported *feature.NotSupportError
	if !errors.As(err, &unsupported) || unsupported.Flag != feature.MergeReturning {
		t.Fatalf("expected MergeReturning support error, got %v", err)
	}
}

func TestDialect(t *testing.T) {
	d := New()

	if d.Name() != dialect.DB2 {
		t.Fatalf("expected dialect.DB2, got %v", d.Name())
	}
	if d.IdentQuote() != '"' {
		t.Fatalf("expected identifier quote to be a double quote")
	}
	if !d.Features().Has(feature.OffsetFetch) {
		t.Fatal("expected OffsetFetch feature to be enabled")
	}
	if !d.Features().Has(feature.Identity) {
		t.Fatal("expected Identity feature to be enabled")
	}
	if d.DefaultVarcharLen() != 255 {
		t.Fatalf("expected default varchar length 255, got %d", d.DefaultVarcharLen())
	}
	if d.DefaultSchema() != "" {
		t.Fatalf("expected empty default schema (current authorization ID), got %q", d.DefaultSchema())
	}
}

func TestAppendBool(t *testing.T) {
	d := New()

	if got := string(d.AppendBool(nil, true)); got != "1" {
		t.Fatalf("expected %q, got %q", "1", got)
	}
	if got := string(d.AppendBool(nil, false)); got != "0" {
		t.Fatalf("expected %q, got %q", "0", got)
	}
}

func TestAppendTime(t *testing.T) {
	d := New()

	if got := string(d.AppendTime(nil, time.Time{})); got != "NULL" {
		t.Fatalf("expected zero time to append NULL, got %q", got)
	}

	tm := time.Date(2026, 3, 4, 5, 6, 7, 123456000, time.FixedZone("test", 2*60*60))
	if got := string(d.AppendTime(nil, tm)); got != "'2026-03-04 03:06:07.123456'" {
		t.Fatalf("expected UTC timestamp, got %q", got)
	}
}

func TestExplicitConstructors(t *testing.T) {
	tests := []struct {
		name   string
		new    func() *Dialect
		target TargetPlatform
	}{
		{"LUW", NewLUW, TargetLUW},
		{"z/OS", NewZOS, TargetZOS},
		{"IBM i", NewIBMi, TargetIBMi},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			d := test.new()
			if d.Target() != test.target {
				t.Fatalf("expected target %v, got %v", test.target, d.Target())
			}
			if !d.targetSetExplicitly {
				t.Fatal("explicit constructor must disable target auto-detection")
			}
			if d.autoDetected {
				t.Fatal("explicit constructor should not mark target as auto-detected")
			}
		})
	}
}

func TestClassifyDBMSName(t *testing.T) {
	tests := []struct {
		name string
		want TargetPlatform
	}{
		{"DB2/LINUXX8664", TargetLUW},
		{"DB2", TargetZOS},
		{"DSN11015", TargetZOS},
		{"AS/400", TargetIBMi},
		{"IDS", TargetLUW},
		{"SOMETHING_ELSE", TargetLUW},
		{"", TargetLUW},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := classifyDBMSName(test.name); got != test.want {
				t.Fatalf("classifyDBMSName(%q) = %v, want %v", test.name, got, test.want)
			}
		})
	}
}

// infoType mirrors the driver's named api.SQLUSMALLINT type to verify
// getDBMSName's reflection-based call works against a non-uint16 named type.
type infoType uint16

type fakeGetInfoConn struct {
	name string
	err  error
}

func (c fakeGetInfoConn) GetInfo(t infoType) (string, error) {
	if t != sqlDBMSName {
		return "", fmt.Errorf("unexpected infoType %d", t)
	}
	return c.name, c.err
}

func TestGetDBMSName(t *testing.T) {
	name, err := getDBMSName(fakeGetInfoConn{name: "DB2/LINUXX8664"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if name != "DB2/LINUXX8664" {
		t.Fatalf("expected %q, got %q", "DB2/LINUXX8664", name)
	}

	if _, err := getDBMSName(fakeGetInfoConn{err: errors.New("boom")}); err == nil {
		t.Fatal("expected error to propagate")
	}

	if _, err := getDBMSName(struct{}{}); !errors.Is(err, errUnsupportedDriverConn) {
		t.Fatalf("expected errUnsupportedDriverConn, got %v", err)
	}
}

func TestCatalogSchema(t *testing.T) {
	tests := []struct {
		target TargetPlatform
		want   string
	}{
		{TargetLUW, "SYSCAT"},
		{TargetZOS, "SYSIBM"},
		{TargetIBMi, "QSYS2"},
	}

	for _, test := range tests {
		d := New(WithTarget(test.target))
		if got := d.CatalogSchema(); got != test.want {
			t.Errorf("target %v: expected catalog %q, got %q", test.target, test.want, got)
		}
	}
}

// TestAppendOffsetLimit verifies pagination SQL generation
func TestAppendOffsetLimit(t *testing.T) {
	tests := []struct {
		name     string
		offset   int64
		limit    int64
		expected string
	}{
		{"no pagination", 0, 0, ""},
		{"limit only", 0, 10, " FETCH NEXT 10 ROWS ONLY"},
		{"offset only", 20, 0, " OFFSET 20 ROWS"},
		{"offset and limit", 20, 10, " OFFSET 20 ROWS FETCH NEXT 10 ROWS ONLY"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			b := make([]byte, 0, 64)
			result := AppendOffsetLimit(b, test.offset, test.limit)
			resultStr := string(result)

			if resultStr != test.expected {
				t.Errorf("Expected %q, got %q", test.expected, resultStr)
			}
		})
	}
}

// TestAppendOffsetLimitNegativeValuesPanic verifies negative offset/limit are rejected
func TestAppendOffsetLimitNegativeValuesPanic(t *testing.T) {
	tests := []struct {
		name   string
		offset int64
		limit  int64
	}{
		{"negative offset", -1, 10},
		{"negative limit", 20, -1},
		{"min int64 offset", math.MinInt64, 10},
		{"min int64 limit", 20, math.MinInt64},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r == nil {
					t.Errorf("expected panic for offset=%d, limit=%d", test.offset, test.limit)
				}
			}()
			b := make([]byte, 0, 64)
			AppendOffsetLimit(b, test.offset, test.limit)
		})
	}
}
