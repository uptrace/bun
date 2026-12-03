//go:build db2

// Db2 tests need IBM's CLI/ODBC driver (cgo), so they are opt-in: go test -tags db2.
package dbtest_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/ibmdb/go_ibm_db"
	"github.com/stretchr/testify/require"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/db2dialect"
	"github.com/uptrace/bun/extra/bundebug"
	"github.com/uptrace/bun/migrate"
	"github.com/uptrace/bun/schema"
)

const db2Name = "db2"

func init() {
	allDBs[db2Name] = db2
	allDialects = append(allDialects, func() schema.Dialect { return db2dialect.New() })
}

func db2(tb testing.TB) *bun.DB {
	dsn, err := db2DSN()
	require.NoError(tb, err)

	sqldb, err := sql.Open("go_ibm_db", dsn)
	require.NoError(tb, err)
	tb.Cleanup(func() {
		require.NoError(tb, sqldb.Close())
	})

	db := bun.NewDB(sqldb, db2dialect.New())
	db.AddQueryHook(bundebug.NewQueryHook(
		bundebug.WithEnabled(false),
		bundebug.FromEnv(),
	))

	require.Equal(tb, "DB<dialect=db2>", db.String())

	return db
}

func db2DSN() (string, error) {
	if dsn := os.Getenv("DB2"); dsn != "" {
		return dsn, nil
	}
	path := os.Getenv("DB2_CONFIG")
	if path == "" {
		return "", fmt.Errorf("set DB2 to a connection string or DB2_CONFIG to an external JSON config file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read DB2_CONFIG: %w", err)
	}
	var config struct {
		Database string      `json:"DATABASE"`
		Hostname string      `json:"HOSTNAME"`
		Port     json.Number `json:"PORT"`
		Protocol string      `json:"PROTOCOL"`
		UID      string      `json:"UID"`
		PWD      string      `json:"PWD"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return "", fmt.Errorf("DB2_CONFIG must contain a JSON object with string connection fields and a numeric PORT")
	}
	fields := []struct{ key, value string }{
		{"DATABASE", config.Database},
		{"HOSTNAME", config.Hostname},
		{"PORT", config.Port.String()},
		{"PROTOCOL", config.Protocol},
		{"UID", config.UID},
		{"PWD", config.PWD},
	}
	var dsn strings.Builder
	for _, field := range fields {
		if field.value == "" {
			return "", fmt.Errorf("DB2_CONFIG is missing %s", field.key)
		}
		fmt.Fprintf(&dsn, "%s=%s;", field.key, field.value)
	}
	return dsn.String(), nil
}

func TestDB2Config(t *testing.T) {
	t.Setenv("DB2", "")
	t.Setenv("DB2_CONFIG", "")

	t.Run("missing configuration", func(t *testing.T) {
		_, err := db2DSN()
		require.ErrorContains(t, err, "set DB2")
	})
	t.Run("connection string takes precedence", func(t *testing.T) {
		t.Setenv("DB2", "DATABASE=example;")
		t.Setenv("DB2_CONFIG", "does-not-exist.json")
		dsn, err := db2DSN()
		require.NoError(t, err)
		require.Equal(t, "DATABASE=example;", dsn)
	})
	t.Run("external configuration", func(t *testing.T) {
		path := t.TempDir() + string(os.PathSeparator) + "config.json"
		t.Setenv("DB2_CONFIG", path)
		for _, port := range []string{`50000`, `"50000"`} {
			config := `{"DATABASE":"example","HOSTNAME":"localhost","PORT":` + port +
				`,"PROTOCOL":"TCPIP","UID":"test_user","PWD":"test_password"}`
			require.NoError(t, os.WriteFile(path, []byte(config), 0600))
			dsn, err := db2DSN()
			require.NoError(t, err)
			require.Equal(t, "DATABASE=example;HOSTNAME=localhost;PORT=50000;PROTOCOL=TCPIP;UID=test_user;PWD=test_password;", dsn)
		}
	})
	t.Run("errors do not include configuration contents", func(t *testing.T) {
		path := t.TempDir() + string(os.PathSeparator) + "config.json"
		t.Setenv("DB2_CONFIG", path)
		for _, config := range []string{`{"PWD":"test_password"}`, `{"PORT":"test_password"}`} {
			require.NoError(t, os.WriteFile(path, []byte(config), 0600))
			_, err := db2DSN()
			require.Error(t, err)
			require.NotContains(t, err.Error(), "test_password")
		}
	})
}

func TestDB2NativeSQL(t *testing.T) {
	t.Run(db2Name, func(t *testing.T) {
		t.Run("migration timestamp", func(t *testing.T) {
			db := db2(t)
			table := bun.Ident("bun_db2_timestamp_migrations")
			_, err := db.NewCreateTable().Model((*migrate.Migration)(nil)).ModelTableExpr("?", table).Exec(ctx)
			require.NoError(t, err)
			t.Cleanup(func() {
				_, err := db.NewDropTable().ModelTableExpr("?", table).Exec(ctx)
				require.NoError(t, err)
			})
			migrator := migrate.NewMigrator(db, migrate.NewMigrations(),
				migrate.WithTableName(db.QueryGen().FormatQuery("?", table)), migrate.WithUpsert(true))
			migration := &migrate.Migration{
				Name: "20261203000000", GroupID: 1,
				MigratedAt: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC),
			}
			require.NoError(t, migrator.MarkApplied(ctx, migration))
			require.NotZero(t, migration.ID)
			require.Equal(t, time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC), migration.MigratedAt)
			id := migration.ID
			migration.GroupID = 2
			require.NoError(t, migrator.MarkApplied(ctx, migration))
			require.Equal(t, id, migration.ID)
			require.Equal(t, time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC), migration.MigratedAt)
		})
		t.Run("identity round trip", func(t *testing.T) {
			db := db2(t)
			type Item struct {
				bun.BaseModel `bun:"table:bun_db2_identity_items"`
				ID            int64 `bun:",pk,autoincrement"`
				Name          string
			}
			mustResetModel(t, ctx, db, (*Item)(nil))
			first := &Item{Name: "first"}
			_, err := db.NewInsert().Model(first).Exec(ctx)
			require.NoError(t, err)
			require.Equal(t, int64(1), first.ID)

			items := []Item{{ID: 100, Name: "explicit"}, {Name: "generated"}, {Name: "generated again"}}
			_, err = db.NewInsert().Model(&items).Exec(ctx)
			require.NoError(t, err)
			require.Equal(t, []int64{100, 2, 3}, []int64{items[0].ID, items[1].ID, items[2].ID})
			var got []Item
			err = db.NewSelect().Model(&got).Where("? <> ?", bun.Ident("id"), first.ID).Order("id").Scan(ctx)
			require.NoError(t, err)
			require.Equal(t, []Item{items[1], items[2], items[0]}, got)
		})
		t.Run("binary round trip", func(t *testing.T) {
			db := db2(t)
			type Item struct {
				bun.BaseModel `bun:"table:bun_db2_binary_items"`
				ID            int `bun:",pk"`
				Data          []byte
			}
			mustResetModel(t, ctx, db, (*Item)(nil))
			items := []Item{
				{ID: 1, Data: []byte{0, 0xff, '\'', '\\', '\n'}},
				{ID: 2, Data: []byte{}},
				{ID: 3, Data: nil},
				{ID: 4, Data: bytes.Repeat([]byte{0xab, 0x00, '\''}, 30000)},
			}
			_, err := db.NewInsert().Model(&items).Exec(ctx)
			require.NoError(t, err)
			var got []Item
			err = db.NewSelect().Model(&got).Order("id").Scan(ctx)
			require.NoError(t, err)
			require.Equal(t, items, got)
		})
		t.Run("recursive CTE", func(t *testing.T) {
			db := db2(t)
			var numbers []int
			err := db.NewRaw(`WITH numbers(n) AS (
			VALUES 1
			UNION ALL
			SELECT n + 1 FROM numbers WHERE n < 3
		) SELECT n FROM numbers ORDER BY n`).Scan(ctx, &numbers)
			require.NoError(t, err)
			require.Equal(t, []int{1, 2, 3}, numbers)
		})
		t.Run("merge", func(t *testing.T) {
			db := db2(t)
			type Item struct {
				bun.BaseModel `bun:"table:bun_db2_merge_items"`
				ID            int `bun:",pk"`
				Name          string
			}
			mustResetModel(t, ctx, db, (*Item)(nil))
			_, err := db.NewInsert().Model(&Item{ID: 1, Name: "old"}).Exec(ctx)
			require.NoError(t, err)
			items := []Item{{ID: 1, Name: "updated"}, {ID: 2, Name: "inserted"}}
			_, err = db.NewMerge().Model((*Item)(nil)).
				Using("(?) AS ? (?, ?)", db.NewValues(&items), bun.Ident("src"), bun.Ident("id"), bun.Ident("name")).
				On("?TableAlias.? = ?", bun.Ident("id"), bun.Ident("src.id")).
				When("MATCHED THEN UPDATE SET ? = ?", bun.Ident("name"), bun.Ident("src.name")).
				When("NOT MATCHED THEN INSERT (?, ?) VALUES (?, ?)",
					bun.Ident("id"), bun.Ident("name"), bun.Ident("src.id"), bun.Ident("src.name")).
				Exec(ctx)
			require.NoError(t, err)
			var got []Item
			err = db.NewSelect().Model(&got).Order("id").Scan(ctx)
			require.NoError(t, err)
			require.Equal(t, items, got)
		})
	})
}
