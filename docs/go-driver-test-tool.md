# Standalone database acceptance tool

## Purpose and boundaries

`cmd/obtest` is a standalone CLI: it neither invokes go test nor imports test packages. Configure one or more OceanBase DSNs to connect, detect modes, create isolated objects, prepare data, run assertions, clean up in reverse order and produce a JSON report in one run. MySQL/Oracle are OceanBase compatibility modes; separate target DSNs express direct, OBProxy, TLS, compression and other connection combinations.

The tool uses public database/sql and oceanbase APIs. Its single main package is split by responsibility, with dependency direction cmd/obtest → oceanbase. It does not access driver internals, add dependencies or change public driver APIs. It uses no global logger: CLI progress goes to stdout and driver logging defaults to silent.

Each scenario creates its own pool and randomly named objects. It uses no existing application tables, creates no users/tenants and never cleans up another run's objects or XA branches. DDL may commit automatically, so cleanup does not rely on rollback. DROP is registered only after confirmed creation. Unknown creation outcomes retain object names for manual confirmation; application commands are never replayed. Failure, timeout and normal interruption all trigger independently timed cleanup of registered resources; cleanup errors fail the scenario.

All scenarios run by default. Mode-inapplicable cases are recorded separately. Missing second identities or deployment-specific fixtures cause skips, not passes. Insufficient privileges, unsupported features and mismatched data fail. Reports include selected scope, actual mode, elapsed time, assertions and cleanup state, without DSNs, passwords or raw server error text.

## Development steps and progress

- [x] Configuration/runner: strict JSON, DSN environment sources, selection, timeouts, interruption, reports, redaction and reverse cleanup; offline regressions verify failure propagation and cleanup after cancellation.
- [x] Database scenarios: CRUD, preparation/client binding, exact numbers/NULL/Unicode/time, transactions/savepoints, metadata, execution summaries, batches, long parameters, table BLOBs, procedure outputs, cursors, Oracle native LOBs/complex types/RETURNING/resource outputs, XA, sessions, warnings, cancellation and user changes.
- [x] Usage instructions, configuration example and links from development progress.
- [x] Before the baseline upgrade: Go 1.25/1.26 build, offline tool checks, unit tests, vet, lint and dependency guards; review found no remaining confirmed issues.
- [ ] Complete real-target acceptance across the required environments. The [MySQL-mode run and fixes on 2026-10-19](live-validation.md) saved baseline/retest reports; the latest full tool run with a disposable second identity returned 35 passed, 0 failed, 2 skipped and 7 not applicable. The 2026-11-03 second direct target returned **79 pass / 0 fail / 3 skip / 14 not applicable** (MySQL 38/0/2/8; Oracle 41/0/1/6); remaining skips are target rejections (MySQL XA suspend/join, Oracle NCLOB). See the [second-target report](live-validation.md). A third independently supplied direct 4.4.2.2 target ran the tool on 2026-11-04 with 70 scenarios: **108 pass / 0 fail / 5 skip / 27 not applicable** (MySQL 52/0/3/15; Oracle 56/0/2/12). The run also exercised the newer `extended-types`, `geometry`, `oracle-spatial`, `floats`, `oracle-urowid`, `oracle-xml`, `oracle-number-scale`, `mysql-charset`, `oracle-binary-float`, `mysql-utf16le`, `oracle-synonym`, `mysql-enum-set`, `mysql-generated-columns`, `char-padding`, `empty-lob`, `metadata-patterns`, `oracle-identity`, `metadata-indexes`, `metadata-routines`, `statement-parameters`, `metadata-type-info` and `views` scenarios live for the first time, all passing. After the target recovered, a full run of all 72 scenarios on 2026-11-04 reached **112 pass / 0 fail / 5 skip / 27 not applicable** (MySQL 54/0/3/15; Oracle 58/0/2/12), including live passes for `identifier-length` and `topology-sources`; with SYS/root-created second identities configured through `change_user_dsn_env`, the final run reached **114 pass / 0 fail / 3 skip / 27 not applicable** (MySQL 55/0/2/15; Oracle 59/0/1/12). The first run of `identifier-length` exposed a scenario assumption only: OceanBase MySQL mode case-folds table identifiers, so the dictionary returns the complete 64-character name in lower case; the scenario now checks equal length plus case folding and the driver needed no change. Skips remain target rejections (MySQL XA suspend/join 1398, Oracle NCLOB 902); both-mode ChangeUser passed once second identities were configured. See the [recovery report](live-validation.md). Skips remain incomplete acceptance; TLS, proxy/multi-node, compression, plugin/KDC and Linux-client combinations are outstanding.

Oracle continuation: [Oracle-mode live validation](live-validation.md) records **35 pass / 1 fail / 4 skip / 5 not applicable**. Sensitive-cursor freshness remains a failure. Splitting NCLOB from BLOB/CLOB adds one scenario; MySQL results from the earlier 44-case catalog retain their historical counts.

## Running the tool

Use a dedicated test database only. The account needs table creation, read/write and deletion privileges for owned objects. Full coverage also requires procedures, functions, Oracle types, dictionary access and XA privileges. The tool creates no accounts and grants no privileges. The database/schema must exist; createDatabaseIfMissing=true is forbidden.

Build at the repository root, then copy the executable to the test machine; the executable needs no Go toolchain:

```powershell
go build -o bin/obtest.exe ./cmd/obtest
$env:OB_DSN = 'oceanbase://test%40tenant:password@127.0.0.1:2881/test?compatibilityMode=auto'
./bin/obtest.exe -config docs/obtest.example.json -report obtest-run-001.json
```

Alternatively, set OB_DSN and run `go run ./cmd/obtest -report obtest-run-001.json` without a configuration file. Linux/macOS builds can use `go build -o bin/obtest ./cmd/obtest`. This stage verified Windows builds/offline entry points only, not other platforms or database execution.

DSNs use the driver's existing URL format; encode username characters such as @. Mode comes from the authenticated physical connection: the tool distinguishes modes through the public catalog API, then pins mode constraints for that target's scenarios. An explicit compatibilityMode=mysql/oracle adds a constraint and fails on mismatch. See [usage](go-driver-usage.md) and the [architecture design](go-driver-architecture-design.md) for TLS, protocol, authentication and routing settings.

These commands neither connect nor create database objects:

```powershell
./bin/obtest.exe -list
./bin/obtest.exe -config docs/obtest.example.json -check
```

-list shows built-in scenarios without configuration/credentials. -check validates the file, primary DSN and Connector configuration, not credentials, privileges, networking, version or optional fixtures. Reports require a new writable path: existing files are never overwritten, and report creation is checked before the first connection.

## Configuration

The [minimal example](obtest.example.json) needs only OB_DSN. Configuration is limited to 1 MiB including whitespace; oversized/unreadable files fail before connecting rather than being parsed after truncation. A file must contain exactly one JSON object. Top-level fields:

| Field | Default | Meaning |
| --- | --- | --- |
| `targets` | Required in files | One or more targets, executed sequentially without concurrent target-object modification |
| `cases` | All 72 | Optional scenario-name array; unknown or duplicate names fail instead of silently reducing coverage |
| `timeout` | `2m` | Independent timeout per scenario and target probe; maximum 1h |
| `cleanup_timeout` | `30s` | Independent timeout per cleanup action; maximum 1h; outside the execution budget |
| `require_all` | `false` | Treat missing-fixture skips as failures; mode-inapplicable cases remain separate |

Each target supports:

| Field | Meaning |
| --- | --- |
| `name` | Unique 1–64-character ASCII letter/digit/underscore/hyphen label, starting with a letter/digit |
| `dsn_env` / `dsn` | Exactly one: DSN environment-variable name or inline DSN; prefer environment sources for credentials |
| `change_user_dsn_env` | Optional second-identity DSN environment name; only identity/default schema are read, not address/protocol. Must use the same endpoint, tenant and mode, and differ from the primary identity |
| `tls` | Optional TLS object for the programmatic `Config.TLSConfig` that a DSN cannot carry. Fields: `server_name` (required), `ca_file` (optional; empty uses system roots) and `client_cert_file`/`client_key_file` (optional pair for mTLS). The driver verifies the server certificate; `InsecureSkipVerify` is not offerable. TLS 1.2 is the minimum, and TLS 1.3 is negotiated when supported |
| `local_import_sql` | Optional deployment-specific LOCAL import SQL containing {table}, requesting filename input; both modes generate LOAD DATA LOCAL INFILE by default |
| `warning_sql` | Optional successful SQL producing nonzero warnings; MySQL defaults to a nonnumeric CAST. Oracle creates a uniquely named invalid procedure, registers its cleanup, and recompiles it on the pinned session to produce a compilation warning; this default needs CREATE PROCEDURE permission |
| `cancel_sql` | Optional long-running SQL; by default, create a table and hold a row lock, then cancel another session's waiting UPDATE |
| `cancel_code` | Optional expected explicit-cancellation server code; defaults to MySQL 1317 / Oracle 1013, also recognizing the exact Oracle 600/70100/-5065 interruption envelope through the complete error chain; other mappings require an explicit override |

warning_sql, cancel_sql and local_import_sql are caller-supplied SQL sent to the server. The tool neither analyzes application-object references nor replays these commands. Use dedicated fixtures only.

To cover both modes and OBProxy in one run, configure each available endpoint separately:

```json
{
  "targets": [
    {"name": "mysql-direct", "dsn_env": "OB_MYSQL_DSN"},
    {"name": "oracle-direct", "dsn_env": "OB_ORACLE_DSN"},
    {"name": "mysql-proxy", "dsn_env": "OBPROXY_MYSQL_DSN"},
    {"name": "oracle-proxy", "dsn_env": "OBPROXY_ORACLE_DSN"}
  ],
  "timeout": "2m",
  "cleanup_timeout": "30s"
}
```

Every listed target is required; missing DSNs fail before any connection. Remove unavailable endpoints rather than treating them as covered. Additional targets can represent compression, OB20, transports or authentication using corresponding DSNs; TLS targets additionally use the `tls` object. The tool does not provision domains, certificates or platform services.

TLS is configured through the `tls` object, not through DSN options:

```json
{
  "targets": [
    {
      "name": "mysql-direct-tls",
      "dsn_env": "OB_MYSQL_DSN",
      "change_user_dsn_env": "OB_MYSQL_CHANGE_USER_DSN",
      "tls": {"ca_file": "/path/to/ca.pem", "server_name": "172.16.2.101"}
    }
  ]
}
```

The same target shape runs all 72 scenarios over TLS. `-check` validates the certificate files and keys as part of connection configuration without connecting. Compression, OB20, checksums and other protocol switches remain DSN options; proxy/multi-node targets still need their real endpoint DSNs.

Oracle mode on OceanBase 4.4.2.2 matches the account name case-sensitively during `COM_CHANGE_USER`, although the initial login accepts other case. Configure `change_user_dsn_env` with the stored uppercase account name (for example `APPUSER@oboracle`, not `appuser@oboracle`); lowercase was rejected with `600 / OBE-00600 ... -4043 Access denied for user`. The driver sends the configured identity unchanged by design.

## Scenarios and generated data

Each scenario uses an independent pool and random uppercase OBT_ object names to avoid Oracle unquoted-identifier case differences. Confirmed creations are registered; tables, procedures, functions and types are dropped in reverse dependency order. Timeout/Ctrl+C still attempts cleanup and reports failures. Forced termination, power loss and remote unavailability cannot guarantee cleanup.

| Scenario | Generated fixtures and assertions |
| --- | --- |
| `connect` | Authentication, initialization, Ping and nonempty OceanBase version |
| `crud` | Create table, insert/update/read/delete, affected counts, mode-specific duplicate-key code and continued use after error |
| `counts-matched`, `counts-changed` | Create integer tables with fixed MatchedRows/ChangedRows. Ordinary Exec, completed Execute summaries and single-item sequential batches check known counts for INSERT, unchanged/changed/unmatched UPDATE and DELETE/empty DELETE; MySQL also checks insert/unchanged/changed upsert branches. Verify no remaining rows and clean up. ChangedRows is MySQL-only; Oracle uses native matched counts. Reseed each entry point; do not compare different products' counts |
| `generated-keys` | MySQL unsigned BIGINT auto-increment table. Exec LastInsertId must equal the stored ID; Execute retains full uint64 decimal IDs. Raise this table's start value and check standard int64 overflow versus exact Execute IDs. UPDATE after every INSERT must not retain generated IDs; verify four rows and clean up. No assumed increment/first ID. Oracle returns are covered by returning |
| `prepare-server`, `prepare-client` | Server/client preparation, repeated reuse, Unicode/quotes/backslashes/NULL and repeated Oracle named parameters |
| `prepare-fallback` | Explicit server PREPARE 1295 preserved by default; with EmulateUnsupportedPstmts the client path creates and drops a real procedure (MySQL only) |
| `scalars` | Exact NUMBER/DECIMAL, Unicode, RAW/binary, leap day, microseconds and NULL through text/parameterized queries. Compare complete dates/times, accepting equivalent trailing zeros but rejecting extra nonzero nanoseconds, fractions beyond nine digits and trailing data. Explicit server prepare, ParseTime off, input wall time from configured location |
| `floats` | DOUBLE (MySQL) / BINARY_DOUBLE (Oracle) bit-exact round trips for 1.5, 1.1, both `MaxFloat64` extremes, the smallest subnormal, negative zero, NULL and a widened float32, including the following label parameter. Oracle compares the stored negative zero against a `TO_BINARY_DOUBLE('-0')` literal through `DUMP` and cross-checks `TO_CHAR` text; MySQL requires the sign bit to survive |
| `mysql-scalars` | Three boundary rows plus all-NULL row: positive/negative >24-hour and zero TIME(6), YEAR, full unsigned/signed BIGINT, integer TINYINT(1), BIT(1/9), empty/NUL VARBINARY and padded BINARY(4). Text/parameterized reads check exact values/NULL/counts, database type/ScanType and binary byte length; explicit server prepare and ParseTime=false |
| `extended-types` | MySQL-only: VECTOR(3), SPARSEVECTOR, ARRAY(INT), ROARINGBITMAP and JSON in one table. Canonical text round trips through text and parameterized reads, a NULL row, CHAR/BLOB metadata and ScanTypes, a dimension-rejected VECTOR with an independent empty-row check, the target's `[NaN,0,0]` → `[0,0,0]` normalization, and JSON extraction of an embedded Unicode name through both read paths (JSON column metadata is intentionally not asserted because the live contract covers value/extract behavior only). The bitmap is written through `rb_from_string` because direct bytes are target-limited (B11) |
| `geometry` | MySQL-only: four shapes (`LINESTRING`, `POLYGON`, `MULTIPOINT`, `GEOMETRYCOLLECTION`) stored through `ST_GeomFromText`, read back as bytes, `ST_AsText` and `ST_SRID` with a zero SRID prefix, then rebound as raw bytes. SRID 4326 must be rejected with the missing-SRS error for every shape from a bound parameter, plus one pure SQL literal control, leaving no row |
| `oracle-scalars` | NVARCHAR2, TIMESTAMP(9) WITH TIME ZONE/LOCAL TIME ZONE and interval columns. Public-type binding/reads, nanoseconds/original TZ offset, equivalent LTZ instant, maximum negative intervals, ROWID rebinding/location and typed NULLs. Text/parameterized reads; server prepare, UTF-16 national charset, configured location retained |
| `oracle-spatial` | SDO_GEOMETRY point and polygon literals, member access (`G.SDO_SRID`, `G.SDO_POINT.X/Y`), OBJECT/collection decoding of the stored value (nested `SDO_POINT_TYPE`, exact `SDO_ELEM_INFO_ARRAY`/`SDO_ORDINATE_ARRAY` elements), and SRID 4326 rejection with 13029 from a pure SQL literal leaving no row. Native OBJECT input needs the deployment type owner, so it stays in the integration suite |
| `oracle-urowid` | 900-character primary key forces an extended `ROWID` pseudocolumn value; the scenario captures it as `oceanbase.URowID` (must exceed 251 bytes), writes NULL/UROWID/NULL rows through one reused prepared statement, compares exact reads and then binds the same value IN OUT through `BEGIN ? := ?; END;` |
| `oracle-xml` | XMLTYPE column holding a Unicode XML literal plus a NULL row; text and parameterized reads expose database type `XMLTYPE` with `string` ScanType and the server-normalized serialization, including its trailing newline |
| `oracle-number-scale` | Oracle-only: `NUMBER(10,-2)` rounding to hundreds on write, `NUMBER(5,8)` values below 0.001, the driver-reported precision/scale (`-2` and `8`), NULL, exact normalized text through both read paths and two 1438 rejections leaving no stored rows |
| `mysql-charset` | MySQL-only: seven strict legacy charsets (cp850, hp8, macroman, swe7, ujis, cp932, eucjpms) with one table each. Text bound in a utf8mb4 session must match the frozen server bytes via `HEX`, `CONVERT(CAST(? AS BINARY) USING <charset>)` must store raw legacy bytes, and with `character_set_results` forced to that charset both text and `HEX` must still decode through text and parameterized reads. DDL runs on the pooled handle while the reads share one pinned session |
| `mysql-utf16le` | MySQL-only: `CONVERT(? USING utf16le)` for non-BMP surrogate pairs, an empty string, U+FFFD and repeated Chinese must decode back to the original UTF-8 while `HEX` equals the exact little-endian UTF-16 bytes; the same value through a SQL literal reports `VARCHAR`/`string` metadata |
| `mysql-enum-set` | MySQL-only: ENUM and SET columns must round trip accepted members as CHAR text, normalize SET input (ordered and deduplicated), keep NULL, and reject invalid ENUM/SET members with 1265 without storing a row; both read paths and the CHAR/string metadata are checked |
| `mysql-generated-columns` | MySQL-only: STORED and VIRTUAL generated columns must be computed from their input column (not bound), follow NULL inputs, be recomputed after an update, keep INTEGER/int64 metadata, and reject an explicit write with 3105 without storing a row |
| `char-padding` | Both modes: writing `ab` into `CHAR(5)` must read back exactly as the server returns it (Oracle pads to `ab   `, MySQL returns `ab`), `WHERE C='ab'` and `RTRIM(C)='ab'` must both match, VARCHAR must stay unpadded, and over-length input must be rejected with 1406 (MySQL) or 12899 (Oracle) without storing a row; declared lengths and CHAR/VARCHAR type names are checked |
| `empty-lob` | Both modes: a server-side zero-length LOB (`'` in MySQL, `EMPTY_BLOB()`/`EMPTY_CLOB()` in Oracle) must scan as a valid empty value while SQL NULL scans as invalid; the raw `[]byte` scan is length 0 versus nil; bound zero-length parameters keep the empty value in MySQL and become NULL in Oracle, which the `CASE WHEN ... IS NULL` flags pin |
| `metadata-patterns` | Both modes: `NamePattern` keeps LIKE semantics (an unescaped `_` also matches any character and `%` matches any run), while an escaped exact name (`/`, `_`, `%`) matches only its own object for plain, wildcard and percent names |
| `oracle-identity` | Oracle-only: `GENERATED BY DEFAULT AS IDENTITY` assigns keys for generated inserts and accepts an explicit key without advancing the sequence; `GENERATED ALWAYS AS IDENTITY` rejects an explicit key with 32795 and stores nothing; `MetadataColumns` reports the identity column as auto-increment while ordinary and defaulted columns stay unset |
| `metadata-indexes` | Both modes: a unique single-column index and a plain two-column index must keep their names, uniqueness flag, column order and sequence in `MetadataIndexes`, the primary-key index must be reported too, and `MetadataServerInfo` must return one row naming the connected mode and a 4.4 version |
| `metadata-routines` | Both modes: a procedure and a function keep their names and kinds in `MetadataRoutines`; the procedure parameters keep order and IN/OUT direction; the function reports an unnamed RETURN row at position zero before its IN argument, and every parameter carries a data type |
| `statement-parameters` | Both modes: `MetadataStatementParameters` over `SELECT ?+?` must report two anonymous placeholders with physical/logical ordinal 1 and 2, a data type, protocol type 8 and bind direction 0, no name or direction, and a mode-correct nullable flag; the same text must bind 3+4 to 7 |
| `metadata-type-info` | Both modes: `MetadataTypeInfo` must return ten documented columns with one row per built-in SQL type family (MySQL 29, Oracle 19), a valid category, no duplicate or unnamed rows, and documented limits for a curated subset including mode-correct auto-increment flags |
| `views` | Both modes: a simple view created over a table accepts INSERT/UPDATE/DELETE through the driver with writes landing in the base table, its predicate filters only reads (a row inserted below the predicate stays hidden), a delete through the view removes the base row, and the dictionaries report the object as VIEW with its two columns |
| `identifier-length` | Both modes: a maximum-length table name (64 characters MySQL, 128 Oracle) and a 128-character column name survive DDL, a bound insert, a select and the table/column dictionaries without truncation (OceanBase MySQL mode may case-fold table identifiers); one character beyond each limit is rejected with the target code (MySQL 1059, Oracle 972) |
| `topology-sources` | Both modes, no database access: an inline DESCRIPTION and an explicit `tnsnames.ora` alias resolve to the documented service and endpoint roles (`TYPE` master/slave mapping, unlabelled `Any`), an OCP JSON endpoint fetched from a local HTTP server resolves through its data envelope, and malformed descriptions, unknown aliases, missing files and non-HTTP OCP endpoints are rejected |
| `oracle-binary-float` | Oracle-only: `BINARY_FLOAT` must hold float32 precision (maximum finite, minimum normal, subnormal, `0.1` rounding) and pass NaN/±Inf unchanged, next to exact `BINARY_DOUBLE` values; metadata type names, `float64` ScanType and absent decimal size are checked through text and parameterized reads, with one NULL row |
| `oracle-synonym` | Oracle-only: a user view plus view/table synonyms are read through ordinary SQL, the table synonym accepts an insert that is visible in the base table, and `MetadataSynonyms` reports exactly one row whose owner matches the target owner, whose target is the view, and whose catalog/database link stay unset |
| `temporal-time-server`, `temporal-time-client` | Both modes, ParseTime=true, explicit server/client preparation and direct reads. Oracle DATE with time, TIMESTAMP(9), TZ with -00:30 offset, LTZ session instant; MySQL DATE/DATETIME(6)/TIMESTAMP(6), signed >24-hour TIME(6), YEAR. Check time.Time ScanType, type names, exact instants/offsets/precision and all-NULL row; MySQL profile 8 retains TIME fractions. Creates an isolated table with normal scenario cleanup |
| `transactions` | Create table, commit/rollback, savepoint rollback, read-only write rejection and final persisted count |
| `metadata` | Owned-table table/column/key dictionary content: catalog/schema/table identity, column names/order/types/length/precision/NULL and primary-key column; two-column ColumnTypes names/types; reject missing/extra rows |
| `metadata-parameters` | Owned table/one seed row; describe positional UPDATE, Oracle repeated-named UPDATE and parameterless SELECT. Check fixed 11 columns, physical/logical positions, normalized names/unknown direction, mode-specific nullability, dimensions and raw protocol bytes. Unknown types/sizes remain unknown; parameter descriptions need not equal application-column definitions. Reread unchanged seed after each description, verify one row, clean up. Metadata always prepares on the server even under client preparation |
| `execution` | Execute, result reads, early Close, completion summary and Ping on the original session |
| `batch` | Duplicate-key location for five preferred strategies, aggregate/per-input codes, completion counts, stop/continue status and rollback. Report observations retain actual strategy; fallback does not prove native capability |
| `batch-rewrite` | MySQL-only, explicitly enable multi-statements and preserve the driver's safety gate; require actual Rewrite for pass. Verify fallback content/counts before reporting native rewrite unavailable as skip |
| `batch-array` | Oracle-only, actual native array binding, aggregate/per-input duplicate codes, completion counts, per-item status and rollback. Requires OceanBase >=4.2.1; sequential fallback is not success |
| `optimized-execution` | Explicit prepare-execute/cache/type-reuse/checksum settings; parameter type changes, NULL, duplicate keys and reads. Actual server optimization still depends on negotiation |
| `reset-full` | Full Reset with standard sql.Stmt working across repeated pool borrows/returns |
| `multi-results` | MySQL-only, explicitly enabled multi-statements; two result-set orders/values/boundaries and original-session reuse |
| `trace` | Queries with application/no trace and client request diagnostics; no claim of server-side trace visibility |
| `long-data` | Generate about 150 KB binary/Unicode text, stream uploads, compare content, roll back and commit |
| `table-blob` | Owned-table BLOB writes/reads/truncation in the original transaction and content after rollback |
| `routines`, `routines-client` | Create procedures/functions using server/client prepare, INOUT/OUT and function results. Deliberate failures must be MySQL 1644 / Oracle 20001 and publish no outputs; every joined-error branch must match without hiding other failures |
| `cursor`, `cursor-update` | Two seed rows, forward/static positioning; update/refresh/insert/delete, post-rollback values and transaction-end invalidation. Single-row batches verify all content, no extra rows and later read errors |
| `cursor-sensitive` | Oracle-only, reposition/read after another session commits an update; requires sensitive-cursor support |
| `returning` | Oracle-only, INSERT RETURNING INTO numeric/text outputs and count |
| `native-lob` | Oracle-only BLOB/CLOB fixtures, streaming read/write, Unicode offsets, truncation and transaction lifetime |
| `native-nclob` | Independent NCLOB Unicode locator reads with UTF-16; exact target 902 rejection is skipped without hiding BLOB/CLOB results |
| `complex` | Oracle-only OBJECT column storage with a server-prepared query, TABLE OF binding through PL/SQL IN/OUT, exact numbers/RAW, distinct ordered first/last values, server NULL-object representation and complete OBJECT OUT identity; rollback. Nested-table column storage is a separate integration capability |
| `resource-outputs` | Oracle-only procedure/temporary LOBs, REF CURSOR/BLOB/CLOB content and closure; single-row REF CURSOR batches reject extra rows/later read errors |
| `xa-one-phase`, `xa-two-phase`, `xa-rollback` | Owned table/unique XID, branch state, prepare/recover, commit/rollback and persisted visibility |
| `xa-suspend`, `xa-join`, `xa-recovery` | Suspend/resume, end/join and recovery after original-connection closure; touch only this run's XID, never another coordinator's branches |
| `session` | schema/catalog, variables, client info and pool isolation after session changes |
| `warnings` | Nonzero protocol warnings, details or explicit mode rejection, and snapshot clearing |
| `cancel-context` | Owned table/transaction lock, another connection's lock wait until context timeout; unchanged original value and usable replacement connection |
| `cancel-query` | Separate helper cancels a lock-waiting command; explicit code across the complete error chain, reusable original session, one-shot token and no persisted side effects. Expected cancellation mixed with other failures must fail |
| `change-user` | Configured second identity, identity switch, old-statement invalidation and standard-pool restoration of original identity |
| `local-import` | Both modes: refuse import before SQL/upload inside a transaction, verify earlier DML still rolls back, then import in autocommit and compare every value/count. No local data file |
JDBC escape syntax (`{d ...}`, `{ts ...}`, `{fn ...}`) is Java Connector/J-specific; the Go driver does not rewrite or emulate it, so no JDBC scenario exists.

Creation, assertion, privilege and protocol errors fail explicitly; ErrUnsupported never becomes success automatically. Exact MySQL 1398 rejection of XA SUSPEND/JOIN and Oracle 902 rejection of NCLOB are reported as unavailable (skip); other or mixed errors still fail, and cleanup failure overrides skip. Strict require_all also fails skips. The tool does not cover every scalar, metadata filter, platform authentication, HA fault or stress combination. This table is the actual scope; see the [plan](go-driver-development-plan.md) and [matrix](go-driver-compatibility-matrix.md) for other acceptance requirements.

## Reports and exit codes

Stdout prints target, scenario, status and elapsed time. JSON records run ID, toolchain/OS, selected scope, actual mode, each result, actual batch strategy and cleanup. Object states include dropped, cleanup_failed and create_unconfirmed. XA retains this run's XID and branch-handling result. Unknown outcomes/recovery failures retain identifiers for manual checks; application SQL is not retried automatically.

| Code | Meaning |
| --- | --- |
| `0` | All applicable selected scenarios passed, with no missing-configuration skips; not all-platform/version acceptance |
| `1` | Execution/assertion/cleanup failure, or a skip under require_all |
| `2` | CLI, configuration or report-file error |
| `3` | No failure, but missing-fixture skips or no applicable scenario passed |

Oracle-only cases on MySQL, and vice versa, are not_applicable, distinct from missing-configuration skip. Unreachable targets fail, with remaining scenarios explicitly not executed; other configured targets continue. Cleanup after successful interruption does not prove all server-side SQL stopped. Check unknown XA outcomes using this run's reported XID.

## Verification at this development stage

Offline tool regressions cover strict configuration, complete CRUD orchestration, rejection of incorrect data, owned-object cleanup after partial creation, independent cleanup after cancellation, cleanup-error propagation, original-session XA cleanup and cancellation error-code matching. In-process fixtures verify the runner, not real database acceptance. The executable depends on neither these fixtures nor Go testing.


[TestScalarsTemporalAssertions](../cmd/obtest/scalars_test.go) covers 32 offline workflows across both compatibility modes and text/parameterized queries: exact values, equivalent trailing fractional zeros, changed dates/times, extra nanoseconds, fractions beyond nine digits and invalid suffixes. A regression rejects excessive fractional precision hidden by shortening the hour to one digit. Each workflow checks scenario status and cleanup of its own table; Oracle DATE must retain the expected midnight, rather than merely match a date prefix. Local fixtures do not prove real server date or precision behavior.

[TestComplexOutputAssertions/TestComplexCollectionAssertions](../cmd/obtest/complex_test.go) covers 20 offline workflows for OBJECT OUT numbers, RAW, schema and attribute order, and collection first/last values, wrong order, duplicates, missing entries, NULL and object/collection schemas. Each workflow checks transaction rollback and reverse cleanup of the table, collection type and object type; equivalent decimal trailing zeros are accepted. Fixtures replace database dependencies and do not prove real type descriptors or server round trips.

[TestMetadataContentWorkflow/TestMetadataSchemaFilters](../cmd/obtest/metadata_test.go) provides 90 offline workflows. Both modes validate complete table/column/primary-key dictionary identities for an owned ID/V table, column order, INTEGER precision/scale, VARCHAR length and NULL, and two-column result metadata. Incorrect values, missing/extra rows, unknown required properties and read/close errors fail. Checks also cover LIKE escaping and exact case matching for nonempty schemas; every result is closed and the complete scenario drops its table after failure. The old count-only implementation incorrectly accepted 50 invalid inputs. Fixtures do not establish acceptance of real dictionaries or permissions.

[TestCursorBatchAssertions](../cmd/obtest/cursor_test.go) provides 22 offline workflows validating single-row batches from ordinary two-column cursors and single-column REF CURSORs: exact values, missing/duplicate/extra rows, read errors after the first row, close errors, invalid/NULL identifiers, and incorrect column width/content. All verify result closure and table cleanup after scenario failure. The old implementation incorrectly accepted 6 invalid batches, which are now rejected. Shared assertions cover forward/static, refresh, sensitive cursors and routine resource outputs; this is not acceptance of real server fetch behavior.

[TestRoutineFailureAssertions](../cmd/obtest/routines_test.go) provides 68 offline workflows across both modes and server/client scenario selections. Each creates three routines, performs two INOUT/OUT rounds, calls a function and triggers a deliberate exception, checking parameter directions/initial values and reverse cleanup. Expected errors, wrapped errors and joined errors whose branches all match are accepted; joined chains containing other errors, including an outer wrapper, must fail. Syntax, privilege, missing-routine, constraint, wrong-mode and zero-code errors, unexpected success, transport failure, timeout and publishing outputs on failure are rejected. The old implementation incorrectly accepted 24 unrelated server errors. Equivalent integration assertions were tightened and only compiled in this run.

[TestRowsAffectedWorkflows](../cmd/obtest/counts_test.go) provides 51 offline workflows using standard-library in-memory connections and independent byte-level protocol fixtures through the actual public driver. They check CLIENT_FOUND_ROWS, three entry points, unexpected/zero counts, counts exceeding int64, server errors and owned-table cleanup after failure. When Execute count overflow evicts the original session, fixtures also check that initialization of a new connection is followed by cleanup of registered tables only. SQL has no parameters and batches contain one Sequential item to isolate the count contract; this does not establish acceptance of multi-item batches, parameter binding or server SQL semantics.

[TestParameterMetadataWorkflow](../cmd/obtest/parameter_metadata_test.go) provides 53 offline workflows checking raw metadata Query/Kind, complete column and parameter identities, reported or unknown descriptions, raw direction bytes, repeated Oracle names, and failure propagation for misplaced/missing/extra rows, invalid nullable/size/protocol ranges, read/close errors and modified seeds. Open results are closed and owned tables are cleaned up after failure. The fixture substitutes public Metadata results to verify tool orchestration/assertions. Existing [driver protocol tests](../internal/catalog/public_runtime_metadata_test.go) cover server prepare, temporary statement closure and server descriptions under PrepareClient; offline evidence is not acceptance of real parameter inference or SQL behavior.

[TestDuplicateKeyWorkflows / TestBatchDuplicateAssertions](../cmd/obtest/duplicate_test.go) provides 56 complete tool workflows and 80 batch-result assertion cases respectively. CRUD/optimized execution checks correct, wrapped or matching joined duplicate-key errors, wrong-mode/syntax/privilege/missing-table/data-too-long/zero-code errors, unexpected success, transport/cancellation errors and owned-table cleanup. Batch checks validate aggregate and per-input error codes, positions, completion counts and stop/continue status; an aggregate error cannot hide a different per-input error. All joined branches are traversed, so duplicate-key errors accompanied by cleanup/transport or other errors fail. Regressions first reproduced the false positives, then passed after correction. Workflows use a substitute SQL driver and batch tests supply results directly; they do not establish acceptance of optimized/native array-binding protocols or real SQL. Corresponding [integration execution-strategy](../internal/statement/strategies_integration_test.go) and [integration batch](../internal/batch/integration/batch_integration_test.go) assertions were strengthened. [Integration helper classification regressions](../internal/integrationtest/database_test.go) run without a database; other database workflows were only compiled.

Duplicate-key errors for owned primary keys follow the pinned OceanBase [OB_ERR_PRIMARY_KEY_DUPLICATE definition](https://github.com/oceanbase/oceanbase/blob/7b0f43693565654bb1d7343f728bc2013dfff959/src/share/ob_errno.def#L695): MySQL mode uses [ER_DUP_ENTRY 1062](https://github.com/oceanbase/oceanbase/blob/7b0f43693565654bb1d7343f728bc2013dfff959/src/share/mysql_errno.h#L79), and Oracle mode uses 1. Neither message text nor SQLSTATE inference is used. Native array-binding diagnostics may omit SQLSTATE, so only the actual error code and input association are required.

Routines, cancellation and duplicate-key checks share strict error-code classification: unwrap each layer and traverse every joined branch; accept only non-nil expected server errors at every leaf. An expected error in one branch must not hide cleanup, timeout or other server errors. `TestCancellationRejectsUnrelatedErrors` covers both default modes and custom codes. The 84 offline cases in `TestExpectedServerErrors` cover 6 duplicate-key/routine/cancellation codes, wrapping/nested joins, typed nil and mixed failures. Database workflows were only compiled.

Codes were checked against pinned OceanBase sources: [unhandled SIGNAL](https://github.com/oceanbase/oceanbase/blob/7b0f43693565654bb1d7343f728bc2013dfff959/src/share/ob_errno.def#L1183) maps to [ER_SIGNAL_EXCEPTION 1644](https://github.com/oceanbase/oceanbase/blob/7b0f43693565654bb1d7343f728bc2013dfff959/src/share/mysql_errno.h#L661). [Oracle error-code conversion](https://github.com/oceanbase/oceanbase/blob/7b0f43693565654bb1d7343f728bc2013dfff959/src/share/ob_errno.cpp#L27832) retains application exception numbers and converts negative values to positive protocol codes, so an owned `RAISE_APPLICATION_ERROR(-20001,...)` should yield 20001. Source and offline fixtures do not replace integration evidence for actual versions/proxies.

[TestMySQLScalarsWorkflow](../cmd/obtest/mysql_scalars_test.go) provides 44 offline workflows: complete boundary values through both read paths, two legal representations of maximum-whole-second/zero TIME and rejection of nonzero out-of-range fractions, integer overflow/precision, TINYINT remaining non-bool, TIME suffixes, BIT width, YEAR zero, empty binary remaining non-NULL, fixed-width zero padding, missing/extra rows, NULL and incorrect metadata. Checks cover original input types, query arguments, Rows closure and owned-table cleanup; fixture metadata and rows do not prove real server behavior.

TIME seeds use maximum whole seconds `838:59:59` and `-838:59:58.999999` to cover range and microseconds respectively. Pinned OceanBase [TIME_MAX_VAL](https://github.com/oceanbase/oceanbase/blob/7b0f43693565654bb1d7343f728bc2013dfff959/deps/oblib/src/lib/timezone/ob_time_convert.h#L159) and [overflow handling](https://github.com/oceanbase/oceanbase/blob/7b0f43693565654bb1d7343f728bc2013dfff959/deps/oblib/src/lib/timezone/ob_time_convert.cpp#L5451) show that nonzero fractions after the maximum whole second cause errors or truncation and cannot be normal seeds. Whole-second output may include six zero microsecond digits; nonzero/extra suffixes remain rejected. Original integration scalar seeds were corrected too; those tests were only compiled in this run.

Scalar scenarios explicitly use `Session.CompatibleMysqlVersion=8` to retain MySQL TIME microseconds during round-trip validation. The default profile 5 returns TIME at whole-second precision; the protocol regression tests cover that compatibility behavior separately.

[TestOracleScalarsWorkflow](../cmd/obtest/oracle_scalars_test.go) provides 32 offline workflows: exact values through both read paths, equivalent LTZ offsets, incorrect national text, TZ offset/precision, LTZ instants, intervals, ROWID binding/location and five typed NULL forms. Checks cover scenario status, owned-table cleanup and public input types; fixtures do not establish real server support for these types.

[Complex-type integration tests](../internal/valuecodec/complex_date_test.go) also use distinct collection seeds and complete OUT-content assertions. DATE accepts only the expected whole-second value or the driver's possible six-zero-microsecond representation; 7 offline positive/negative cases verify this assertion. Database workflows were only compiled, not executed, in this run.

The generated-key scenario executes `ALTER TABLE ... AUTO_INCREMENT=9223372036854775808` on its own table, requiring corresponding DDL privileges and target-version support for the unsigned BIGINT auto-increment range. It does not change global or tenant auto-increment settings. Standard `LastInsertId` returns int64, so out-of-range values are checked for overflow errors and stored range only; the Execute summary supplies exact full-ID comparison. 31 public-driver/in-memory-protocol workflows check assertions, boundaries and cleanup after failure; they do not prove real version-specific allocation behavior.

The current minimum Go version is 1.26. Before the upgrade, full-package builds, unit tests, vet and integration compilation passed on Windows amd64 with Go 1.25.0/1.26.0. See [development progress](go-driver-development-progress.md) for successive evidence covering repeated tool regressions, repository-wide golangci-lint with ordinary/integration tags, Windows/386, `-list`, configuration `-check` and documentation checks. All 72 scenarios have live evidence from the 2026-11-04 plaintext direct runs and again from the 2026-12-15 TLS-enabled direct run (114 pass / 0 fail / 3 skip / 27 not applicable each, MySQL 55/0/2/15 and Oracle 59/0/1/12); CI only adds the database-free `-list` check. `TestScenarioDocumentation` fails the unit suite when the registry and the scenario table above disagree in either direction.

The new temporal scenarios have offline workflow coverage only. TestParsedTemporalTypes skipped all 24 target cases because no DSNs were configured for this change; compilation, offline checks and unit tests must not increase the database acceptance count. Earlier live results retain their historical scope.
