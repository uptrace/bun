## Running tests

To run tests, you need Docker which starts PostgreSQL and MySQL servers:

```shell
cd internal/dbtest
./test.sh
```

To ease debugging, you can run tests and print all executed queries:

```shell
BUNDEBUG=2 TZ= go test -run=TestName
```

### Db2

The shared database suite includes Db2 when built with `-tags db2`. Install
IBM's Db2 CLI/ODBC client driver and configure the environment required by
[go_ibm_db](https://github.com/ibmdb/go_ibm_db) first. Normal test runs do not
load the Db2 driver.

Use a disposable database/schema: these tests drop and recreate tables. Docker
is not required for local Db2 testing. Set `DB2_CONFIG` to the path of an
external JSON config containing `DATABASE`, `HOSTNAME`, `PORT` (a number or
numeric string), `PROTOCOL`, `UID`, and `PWD`. Alternatively, set `DB2` to a
connection string; it takes precedence over `DB2_CONFIG`. Missing configuration
fails the tests rather than silently skipping or using default credentials.
Do not copy the config file or its credentials into the repository.

For example, in PowerShell, point to your existing config outside the checkout:

```powershell
$env:DB2_CONFIG = 'C:\path\outside\checkout\config.json'
Set-Location internal\dbtest
```

From `internal/dbtest`, run the connection check before the shared tests:

```shell
go test -tags db2 -v -count=1 -run '^TestDB$/^db2$/^testPing$' .
go test -tags db2 -v -count=1 -timeout 20m -run '^(TestDB|TestORM|TestModelHook|TestQueryHook|TestSoftDelete|TestQuery|TestSelectQueryClone|TestAlterTable|TestMigrate|TestAutoMigrator_CreateSQLMigrations|TestAutoMigrator_Migrate|TestDatabaseInspector_Inspect|TestBunModelInspector_Inspect|TestDB2NativeSQL)$/^db2$' .
```

The selector avoids connecting to the other database backends. Running with
`-tags db2` without a selector also requires the other test databases.
Registration in the shared suite is not a guarantee of full Db2 compatibility;
failures must be investigated rather than broadly skipped. Query snapshot
tests create missing snapshots, which must be reviewed before being committed.
These snapshots test SQL formatting, including caller-supplied expressions;
they do not execute every statement against Db2.

Db2 uses `SYSIBM.SYSDUMMY1` for tableless SELECTs, CLOB storage for JSON type
tags, and `FINAL TABLE (INSERT ...) ORDER BY INPUT SEQUENCE` to retrieve
generated identities and defaults in insertion order. Binary values are written
as `BLOB(X'...')` constants, concatenated in 16,000-byte chunks to stay within
Db2's hex constant limit. Quote identifiers in raw SQL using `bun.Ident`;
unquoted identifiers are folded to uppercase by Db2.

Runtime tests explicitly skip PostgreSQL-style `ON CONFLICT`, cascading
foreign-key updates, and CTE-prefixed bulk UPDATE syntax that Db2 does not
support. Db2-native MERGE and recursive CTE execution are covered separately.
`On(...)`, `Replace()`, and MERGE returning clauses are rejected with an
error; use MERGE for upserts.
Schema inspection and automatic schema migration remain unsupported and are
reported as skips by the existing capability checks.

## Releasing

The release script generates `CHANGELOG.md` with `npx`, which requires Node.js 22 or later.

1. Run `release.sh` script which updates versions in go.mod files and pushes a new branch to GitHub:

```shell
TAG=v1.0.0 ./scripts/release.sh
```

2. Open a pull request and wait for the build to finish.

3. Merge the pull request and run `tag.sh` to create tags for packages:

```shell
TAG=v1.0.0 ./scripts/tag.sh
```

## Documentation

To contribute to the docs visit https://github.com/uptrace/bun-docs
