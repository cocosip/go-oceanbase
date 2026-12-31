# Live database validation record

**Protocol model:** Oracle mode here means OceanBase's Oracle compatibility mode, not Oracle protocol; both compatibility modes use OceanBase's own wire protocol (MySQL-compatible base plus OceanBase extensions).

This is the single authoritative record of live-database evidence for the Go driver. It merges the formerly separate dated reports (2026-10-19 through 2026-12-15). Connection settings are never stored here: DSNs, accounts and passwords are supplied only through process environment variables. Every result is finite, targeted evidence for the stated target/version; nothing here claims acceptance of unexercised deployments.

## Current v0.5.1 baseline (2026-12-30, 76 scenarios, direct TLS and single-node ODP)

Go 1.27.5 on Windows/amd64, OceanBase 4.4.2.2, ODP 4.4.1.0. A single
`cmd/obtest` run covered all 76 scenarios per target. Direct connections
verified the CA and IP SAN; the plaintext ODP targets used `ob20=off`. Tenant
administrators ran the fixtures with business accounts as second identities.

| Target | Pass | Fail | Skip | Not applicable |
| --- | ---: | ---: | ---: | ---: |
| MySQL direct TLS | 59 | 0 | 2 | 15 |
| Oracle direct TLS | 61 | 0 | 1 | 14 |
| MySQL ODP classic | 59 | 0 | 2 | 15 |
| Oracle ODP classic | 61 | 0 | 1 | 14 |
| **Total** | **240** | **0** | **6** | **58** |

The four scenarios added on 2026-12-30 (`collation`, `create-database`,
`read-timeout`, `skip-version-probe`) passed on their applicable targets
(12 pass / 0 fail / 4 not applicable per four-target run). The six skips
remain the known server rejections: MySQL XA SUSPEND/JOIN 1398 (2 routes × 2)
and Oracle NCLOB 902 (2 routes).

Focused live checks with current source on 2026-12-30:

- `TestCreateDatabaseSessions`: MySQL direct TLS and ODP profiles passed
  creation/selection/InitSQL/replacement/cleanup; Oracle verified configuration
  rejection.
- `TestReadTimeoutSessions`: all four profiles passed using the default
  held-row-lock fixture (one-second read budget, timeout, eviction, replacement).
- `TestSessionCollation`: MySQL direct TLS and ODP passed `utf8mb4_bin` and
  `utf8mb4_general_ci` baseline restoration/comparison/Unicode round trips;
  Oracle verified configuration rejection.
- `TestVersionProbeSessions`: direct and ODP profiles passed in both modes;
  direct profiles also passed over TLS. Oracle sensitive cursors rejected with
  `ErrUnsupported` when the version was unknown.
- ODP protocol probe: a Go session using `ob20=required` through 2883 executed
  `SELECT 1`; on the ODP host `SHOW PROXYSESSION` showed that tenant session
  `server_protocol=OceanBase 2.0`, and `SHOW PROXYCONFIG` reported
  `server_protocol=OceanBase 2.0`, `compression_algorithm=zlib:6`,
  `enable_ob_protocol_v2_with_client=True`.
- ODP administration boundary: the driver cannot use `root@proxysys`: default
  initialization's `SELECT ob_version()` returns server error 1235, and with
  `skipVersionProbe=true` the required autocommit OK-status check rejects the
  proxysys session. Host `obclient` executed `SHOW PROXYCONFIG` /
  `SHOW PROXYSESSION` successfully; ODP administration remains outside the
  driver's tenant-SQL scope.

## 2026-12-29 baseline (72 scenarios, direct TLS and single-node ODP)

Go 1.27.5 on Windows/amd64, OceanBase 4.4.2.2, ODP 4.4.1.0. A single
`cmd/obtest` run covered all 72 scenarios per target in 2m51s. Direct
connections verified the CA and IP SAN. The plaintext ODP targets used
`ob20=off`. The tenant administrators ran the fixtures with business accounts
as second identities. Business accounts alone lacked privileges for several
cases including MySQL batch rewrite and Oracle views and synonyms.

| Target | Pass | Fail | Skip | Not applicable |
| --- | ---: | ---: | ---: | ---: |
| MySQL direct TLS | 55 | 0 | 2 | 15 |
| Oracle direct TLS | 59 | 0 | 1 | 12 |
| MySQL ODP classic | 55 | 0 | 2 | 15 |
| Oracle ODP classic | 59 | 0 | 1 | 12 |
| **Total** | **228** | **0** | **6** | **54** |

MySQL XA SUSPEND and JOIN returned 1398 and Oracle NCLOB returned 902 on
each route. Several earlier runs overlapping other tests saw 10-second
timeouts and intermittent server and transport errors. The final run used
`connectTimeout=30s` and a 60-second scenario timeout. Driver defaults remain
unchanged. This run establishes functional coverage only.

The separate required-OB20 ODP run covered 71 scenarios per mode with 112
passes, zero failures, three skips and 27 inapplicable results. Local import
was excluded after both modes rejected it under OB20. A large Oracle
client-prepared script also failed in a separate integration test under OB20.
Both paths passed with classic framing. Required checksum, proxy checksum and
full-link trace connection probes passed in both modes. Required classic
compression was rejected on both ports. See [ODP guidance](go-driver-usage.md#odp-4410).

The four-profile integration run used plaintext and classic proxy defaults.
All packages except `internal/diagnostic` passed together. Its full-link
trace test combined required tracing with disabled OB20. After explicitly
requiring OB20, the package passed separately. Both required-OB20 proxy
`TestLongParameters` profiles passed the 2,250,000-byte hash comparison,
text check, rollback and commit with smaller upload pieces.

During the original proxy cancellation test, a timed-out autocommit update
could persist. The revised scenario uses a transaction for the waiter. A
5-second session transaction timeout limits lock lifetime in the test, but
expired transactions may remain visible in server monitoring. The test
does not establish that an autocommit write was rolled back on disconnect.

## Previous baseline (2026-12-15, TLS-enabled direct target)

Target: single-node OceanBase 4.4.2.2 at `172.16.2.101:2881` (Enterprise trial), tenants `obmysql` and `oboracle`, SQL TLS enabled (TLS 1.3 negotiated, server minimum TLS 1.2) and plaintext still accepted; no OBProxy/OCP/multi-node. Go 1.27.4, Windows/amd64. Tool: `cmd/obtest` with 72 scenarios and programmatic `tls` target objects (`ca_file`, `server_name=172.16.2.101`), plus `change_user_dsn_env` second identities (`appuser@obmysql`, `APPUSER@oboracle`).

| Target | pass | fail | skip | not applicable |
| --- | --- | --- | --- | --- |
| mysql-direct-tls | 55 | 0 | 2 | 15 |
| oracle-direct-tls | 59 | 0 | 1 | 12 |
| **Total** | **114** | **0** | **3** | **27** |

The TLS acceptance run took 1m05s. Skips are server rejections only: MySQL `xa-suspend`/`xa-join` (1398) and Oracle `native-nclob` (902). Both-mode `change-user` passed. The full `go test -tags=integration ./... -count=1` suite passed with `OB_TEST_TLS_CA`/`OB_TEST_TLS_SERVER_NAME` set; plaintext-only receipt-loss/result-tail-loss fixtures skip in that mode and were run in a separate plaintext pass (`-p 1`, all `ok`). See the [2026-12-15 section](#2026-12-15-tls-enabled-direct-target) for TLS probes, fixture notes and the transient-run record.

## 2026-11-04 recovery baseline (historical, plaintext)

Target: repaired OceanBase 4.4.2.2 direct endpoints (MySQL mode `risdb`, Oracle mode `RISDB`), single endpoint, **no TLS**, no OBProxy/OCP/multi-node. Tool: `cmd/obtest` with `dsn_env` targets plus `change_user_dsn_env` second identities.

| Target | pass | fail | skip | not applicable |
| --- | --- | --- | --- | --- |
| mysql-direct | 55 | 0 | 2 | 15 |
| oracle-direct | 59 | 0 | 1 | 12 |
| **Total** | **114** | **0** | **3** | **27** |

Skips are server rejections only: MySQL `xa-suspend`/`xa-join` (1398) and Oracle `native-nclob` (902). Both-mode `change-user` passes with the second identities. The full integration suite (`go test -tags=integration ./... -count=1`) is `ok`, and `TestChangeUserFailure`/`GuardSessions`/`ResourceInvalidation`/`Sessions` pass for both direct modes (proxy profiles skipped as unconfigured).

### Second identities and privilege probes

- Created `OBGO_SECOND` in the Oracle tenant through the supplied `SYS` account (`CREATE SESSION`) and `obgo_second` in the MySQL tenant through `root` (`SELECT` on the test schema). Direct logins must carry the tenant suffix (`user@tenant`); without it the server answers 1045 `using password: NO`.
- Table-level `GRANT SELECT` appears in the grantee's `USER_TAB_PRIVS` (`GRANTEE OWNER TABLE_NAME GRANTOR PRIVILEGE GRANTABLE HIERARCHY`). The probe table was dropped afterwards.
- Column-level grants are rejected by 4.4.2.2 Oracle mode (`GRANT SELECT (ID) ON ...` and `GRANT SELECT(ID) ON ...` → OBE-00969; `GRANT SELECT ON t(ID)` → OBE-00900), so `USER_COL_PRIVS` stays empty by server design.
- `ALL_TAB_PRIVS` on this target only shows the session's own grants; cross-user verification uses the grantee's `USER_*` views.

### identifier-length failure and repair

The first post-recovery `mysql-direct identifier-length` run failed with "long table name was truncated in the dictionary". Pure-SQL control returned the same 64-character name lower-cased (`lower_case_table_names=1` semantics), not truncated. The acceptance scenario assumed byte equality; it now requires equal length with MySQL case folding (Oracle stays exact) and has an offline `folded-table` fixture. The driver needed no change.

### Integration and durability

`go test -tags=integration ./... -count=1` is green. `OB_TEST_STABILITY_ROUNDS=500` `TestConcurrentPoolTransactions` passed both modes: 4 workers × 500 rounds = 2,000 transactions and 1,000 commits per mode, `pool_open=4`, `in_use=0`.

### Remaining environment boundaries (as of 2026-11-04; superseded by the TLS run above)

TLS/mTLS, required compression, OBProxy/multi-node/OCP, plugins/KDC, B21 proxy reauthentication and Linux client transports cannot be exercised on the supplied endpoints; see the [compatibility matrix §0](go-driver-compatibility-matrix.md#0-server-side-unavailable-verification-release-boundary). They are deployment boundaries, not Go implementation gaps.

### Reproduction

```sh
go run ./cmd/obtest -config <config.json> -check
go run ./cmd/obtest -config <config.json> -report <unused-path>.json
go test -tags=integration ./... -count=1 -timeout 60m
```

The config lists targets by `dsn_env` (and optionally `change_user_dsn_env`); never inline DSNs.

## History at a glance

| Date | Target / tool | Result | Unique conclusion |
| --- | --- | --- | --- |
| 2026-12-30 | 76 scenarios, 4 targets (direct TLS + ODP), current source | **240/0/6/58**; focused integration tests + ODP protocol probe | New collation/create-database/read-timeout/skip-version-probe scenarios pass; previously compiled-only tests pass live; ODP OB2.0 negotiation confirmed; proxysys admin boundary documented |
| 2026-12-15 | TLS-enabled direct 4.4.2.2 at 172.16.2.101:2881, `obtest` + integration | **114/0/3/27** over TLS; full TLS and plaintext integration suites | Base TLS verification, whole acceptance suite over TLS, TLS fixture env vars and obtest `tls` target object; mTLS/rotation and compression remain open |
| 2026-10-19 | MySQL 4.4.2.2, `obtest` + integration | initial 30/6/1/7; retest 33/0/4/7 | First MySQL target; six failures reproduced and fixed |
| 2026-10-19 | Oracle 4.4.2.2, `obtest` + integration | 15/21/3/5 → 35/1/4/5 | Ten shared-driver defects fixed |
| 2026-10-20 | Both modes, release review | MySQL 35/0/2/8, Oracle 38/0/2/5 | Sensitive cursor refresh fixed; Connector/J 2.4.14 alignment |
| 2026-10-24 | Both modes, binary double | 5 configurations/mode, 67 inputs/mode | Type-257 corruption fixed; capability bit 4 requested/acknowledged |
| 2026-11-03 | First direct target (H03) | G subsets pass | B14 silent row loss avoided; SDO repair; extended types |
| 2026-11-03 | Second direct target | 79/0/3/14 (MySQL 38/0/2/8, Oracle 41/0/1/6) | B21 proxy reauthentication discovered; restricted metadata |
| 2026-11-03 | Native reset + probes | 76/0/5/13 acceptance | COM_RESET works, eviction kept; C02 1295 only for argument-less commands |
| 2026-11-03 | Charsets + Oracle NUL | focused suites | Seven more strict charsets; 1 MiB client-literal boundary |
| 2026-11-03 | Temporal/national complex | 15 configurations, 0 failures | Named collections keep 9 digits; anonymous header rounds to 6 |
| 2026-11-04 | Third direct target | 70 scenarios: 108/0/5/27 | 23 scenarios first live pass; B16/B17/B11/B01/S01 reproduced |
| 2026-11-04 | Recovery + second identity | **114/0/3/27** | ChangeUser passes both modes; table grants verified |

## 2026-10-19 MySQL baseline

OceanBase MySQL mode, `ob_version()=4.4.2.2`; Windows amd64, Go 1.27.2, TCP, utf8mb4, TLS disabled. The first partial run scored 30 pass / 6 fail / 1 skip / 7 not applicable. Reproduced failures and repairs:

- `metadata`: test consumers still scanned the old 13-column result; fixtures and consumers now use the 15-column contract (auto-increment/generated flags included).
- `session`: quoted numeric `wait_timeout` returned 1232; numeric system variables now use normalized integer literals, strings keep quoting.
- `local-import`: `LOAD DATA` implicitly committed, surviving `ROLLBACK`; import now refuses local/manual transactions and XA-used sessions before sending SQL or reading input, preserving earlier DML for rollback.
- `batch-rewrite`: initialization depended on a variable absent on the target (1193); the driver falls back only for that error and never counts fallback as native rewrite.
- `xa-suspend`/`xa-join`: the server rejects reassociation with 1398; only this exact flag rejection is classified as unavailable.
- Packet-capability rejections are skipped explicitly; strict mode still fails required missing capabilities.

Retest: 33 pass / 0 fail / 4 skip / 7 not applicable (skips: native rewrite, XA suspend/join, change-user without a second identity). The full MySQL integration package exited 0 with 12 explicitly skipped children (rewrite, RETURNING, discovery/failover, five packet modes, change-user, two XA variants). Two more defects were fixed afterwards: multi-statement import bypassed the transaction guard, and numeric-looking string assignment corrupted `ob_trace_info` values.

## 2026-10-19 Oracle baseline

Initial run: 15 pass / 21 fail / 3 skip / 5 not applicable. Ten shared-driver defects were fixed: combined-execution checksum, FLT metadata split across frames, real ROWID leading marker, LTZ interpolation precision, 4.4 locator header `0x00018401`, FREETEMPORARY guarding, `ALL_TAB_COLS` for table BLOB targeting, dictionary ordinal computation, numeric session variables in Oracle mode, XA recovery XID version byte, and managed-transaction prepare metadata bits.

Final standalone selection: 35 pass / 1 fail / 4 skip / 5 not applicable. The remaining failure was sensitive-cursor visibility; it was fixed on 2026-10-20. Oracle XA passed all six workflows (unlike MySQL's 1398 rejection); cancellation surfaces 600/70100/-5065; NCLOB (902), CURSOR(subquery) (902) and nested-table storage (600/-4007) are target restrictions.

## 2026-10-20 release validation

Release decision: no reviewed release-blocking code gap within the documented scope; no tag/package was published.

Changes: OceanBase Oracle-mode sensitive cursors now refresh by ROWID (opening snapshot semantics, positional ordering and hidden column preserved); LOCAL import transaction safety shared by both modes; MIT license; four-session concurrent transaction test; correct learned OBJECT/collection examples.

Live evidence: `obtest` MySQL 35/0/2/8 and Oracle 38/0/2/5; integration events MySQL 212/0/6 and Oracle 200/0/9; a four-session workload completed 24,000 transactions per mode with pool open=4/in-use=0; race and minimum-Go/no-cgo suites passed.

Official Connector/J 2.4.14 alignment reproduced MySQL XA SUSPEND/JOIN 1398, Oracle NCLOB 902, nested-table column 600/-4007 and storage clause 900; for `SELECT CURSOR(...)`, prepared returned 902 and JDBC text decoding threw while Go returned `ErrUnsupported` (not generalized to all CURSOR forms). Compression default/threshold gaps were corrected; no additional server version was required.

## 2026-10-24 binary double

Type 257 (`01 01`) was interpreted as TINYINT, truncating the float payload; Oracle reproduced MaxFloat64 → `-1` (ordinary) and 603 (combined). The fix restores type 5, zero flags and eight IEEE-754 bytes, and logs in with capability bit 4; the server acknowledged 7 (locator-v2 1 + metadata 2 + binary-double 4). Five configurations per mode × 67 inputs passed, including ±MaxFloat64, subnormals, float32 and NULL; independent `TO_CHAR` readback parsed back to the exact float64 bits. Oracle normalizes negative zero (also reproduced with literal SQL). Older servers without capability 4 remain unverified.

## 2026-11-03 first direct target (H03)

Targeted MySQL and Oracle integration tests passed on a supplied 4.4.2.2 target. G01/G03/G04/G05a/G07a/G07b subsets were re-exercised; B14 silent row loss was avoided by disabling the optional general combined optimization for exactly 4.4.2.2 while keeping required OUT/RETURNING; the SDO repair and extended types passed; PL prerequisites and B-class rejections (RECORD/ANYDATA, anonymous LOB headers, NCLOB, MySQL XA) were re-confirmed. No new client gap was recorded.

## 2026-11-03 second direct target

Independent 4.4.2.2 direct target (Windows amd64, Go 1.27.2; no TLS/OBProxy). Acceptance: **79 pass / 0 fail / 3 skip / 14 not applicable** (MySQL 38/0/2/8, Oracle 41/0/1/6); full integration suite `ok`; G subsets re-verified.

- ChangeUser passed in both modes with disposable second identities; `TestChangeUserSessions`/`TestChangeUserFailure` green.
- Oracle initial ProxyUser login applied the target (`CURRENT_USER`=target, `PROXY_USER`=proxy), but `COM_CHANGE_USER` succeeded while reverting `CURRENT_USER` to the proxy account and never applied the target. The driver does resend `__ob_client_proxy_user_name`, so this is the target's behavior (**B21**); the driver rejects the proxy target on exactly this version before sending.
- Restricted identities passed metadata visibility (one table / three columns / one primary key; invisible schema returns zero rows). Metadata filters passed; Oracle referenced-column filtering took about 9.7 s and exceeded the default 10 s timeout (**B22**), so that combination is skipped.
- Stability: `TestConcurrentPoolTransactions` with 2,000 rounds per mode (8,000 transactions, 4,000 commits) passed with `pool_open=4`, `in_use=0`. Prepare fallback: 1295 for `CREATE/DROP PROCEDURE`; with `EmulateUnsupportedPstmts` the explicit statement falls back to client interpolation. Receipt-loss handling passed for plain COMMIT, MySQL XA and Oracle combined-PL XA.

## 2026-11-03 native reset and probes

`COM_RESET_CONNECTION` (0x1F) succeeds in both modes and resets session settings (including the driver's `time_zone` baseline), but `ResetFull` keeps evicting the physical connection: `database/sql` reuses statement ids after an in-place reset, and the server then answers 1243/HY000 (MySQL) or 600/HY000 (Oracle). This is a standard-library statement-ownership boundary, not a server capability gap.

C02: 44 enumerated MySQL statements plus 26 procedure/event/replication statements were server-prepared; only `CREATE/DROP PROCEDURE` returned 1295, and every argument-bearing variant returned 1064, so automatic prepare fallback is unreachable on this target; explicit `sql.Prepare` gained the same fallback. Oracle warnings: `SHOW WARNINGS`/`SHOW COUNT(*) WARNINGS` return 900, `DBA_ERRORS` returns 942, so only the count exists (C11 stays client-scope). Acceptance this round: 76 pass / 0 fail / 5 skip / 13 not applicable.

## 2026-11-03 additional charsets and Oracle NUL

Implemented CP850, HP8, MACROMAN, SWE7, UJIS, CP932 and EUCJPMS (handshake ids, 14 result collation ids, strict OceanBase mappings verified by decoder-table and reversible encoder hashes). `TestMySQLCharsets` passed all 18 connection charsets; `TestMySQLAdditionalCharsetColumns` passed 14/14 column cases including frozen HEX bytes and UTF-8 observation. SWE7 cannot represent `@`, so the tenant-qualified identity cannot log in with SWE7; the driver does not downgrade identity encoding. Native bytes conversion applies the parameter's UTF8 collation on this target, so binary conversion must be explicit.

Long Oracle client-prepared NUL literals now use a collision-free `REPLACE('a01b','01',CHR(0))` marker. 12,003/98,304/196,608-byte values passed byte-for-byte; the target rejects the NUL-bearing literal above exactly 1 MiB (600/22001, -5098), which is a VARCHAR2 literal limit rather than SQL size; server preparation works beyond it. The driver keeps its rendering and refuses to silently switch strategy, truncate or retry.

## 2026-11-03 temporal and national complex parameters

Native complex TIMESTAMP members use the 12-byte wall-time layout; anonymous result descriptors for types 202/207/208 were implemented, and named TIMESTAMP collections keep dictionary identity so INOUT preserves precision. Complex NCHAR/NVARCHAR2 input must use the connection charset; scalar `NString` and complex output keep national-charset behavior. `TestOracleComplexTemporalNational` ran 15 configurations with zero failures/skips (TIMESTAMP(9) collections, named/anonymous INOUT, NVARCHAR2/NCHAR collections, nested OBJECT wall fields). Anonymous TIMESTAMP INOUT rounds to six fractional digits on this target while named collections preserve nine; callers needing nanoseconds must supply the named `Type`.

## 2026-11-04 third direct target

Independent 4.4.2.2 target (Go 1.27.3, Windows/amd64; no second identity, TLS or OBProxy). The run with the then-registered 71 scenarios (one later-withdrawn Java-only scenario) reached 110 pass / 0 fail / 5 skip / 27 not applicable; after withdrawal the registered baseline is 72 scenarios, recorded as 108/0/5/27 for the 70 scenarios executed before recovery. Skips: MySQL XA suspend/join (B01), Oracle NCLOB (S01), change-user without a second identity.

Twenty-three scenarios passed live for the first time: `extended-types`, `geometry`, `oracle-spatial`, `oracle-urowid`, `oracle-xml`, `oracle-number-scale`, `mysql-charset`, `oracle-binary-float`, `mysql-utf16le`, `oracle-synonym`, `mysql-enum-set`, `mysql-generated-columns`, `char-padding`, `empty-lob`, `metadata-patterns`, `oracle-identity`, `metadata-indexes`, `metadata-routines`, `statement-parameters`, `metadata-type-info`, `views`, `floats` (both modes), plus offline `identifier-length` then live-verified after recovery. The full integration suite passed; B16/B17/B11/B01/S01 were reproduced. After this run the target started returning `wire: read after 0 bytes: EOF` on every statement while TCP 2881 still accepted connections; the server was later repaired and the results above were superseded by the current baseline.

## 2026-12-15 TLS-enabled direct target

Target: OceanBase Enterprise 4.4.2.2, single node `172.16.2.101:2881`, tenants `obmysql` (MySQL mode) and `oboracle` (Oracle mode). The manual records TLS enabled on 2881 with a self-signed CA, server certificate CN/SAN `172.16.2.101`, TLS 1.3 negotiated, minimum TLS 1.2, `ssl_client_authentication=TRUE`, and no enforcement (`--skip-ssl` plaintext still accepted). Trial license expires 2027-06-12; the 4C/7G host is development/test only.

### TLS probes

Read-only probes with the current driver `Config.TLSConfig` (root CA loaded from the server `ca.pem`, `ServerName=172.16.2.101`):

- MySQL `root@obmysql` and `appuser@obmysql`, Oracle `sys@oboracle` and `appuser@oboracle`: all connected over TLS and executed queries; version `5.7.25-OceanBase-v4.4.2.2`.
- With client `MinVersion=tls.VersionTLS13`: connection succeeded, confirming TLS 1.3 works.
- With `ServerName=wrong.example`: handshake failed with `x509: certificate is valid for localhost, not wrong.example`, confirming server certificate verification is active.
- With `TLSConfig=nil`: connection succeeded, confirming the endpoint still permits plaintext.
- With `Protocol.Compression=FeatureRequired`: `oceanbase: unsupported capability: compression`, confirming ENV02 is still unavailable on this endpoint.
- `SHOW STATUS LIKE 'Ssl_cipher'` returned no rows (MySQL) or syntax error 900 (Oracle) on this server, so cipher evidence relies on the TLS handshake plus CA/hostname negative control.

### Acceptance and integration over TLS

- `obtest` target `tls` object (`ca_file`, `server_name`) was added to `cmd/obtest`; `-check` validated the certificate configuration without connecting. All 72 scenarios ran twice per mode with TLS on: 114 pass / 0 fail / 3 skip / 27 not applicable, run time 1m05s. MySQL `change-user` used `appuser@obmysql`; Oracle used `APPUSER@oboracle` as the second identity.
- Full `go test -tags=integration ./... -count=1 -timeout 60m` passed with `OB_TEST_TLS_CA` and `OB_TEST_TLS_SERVER_NAME=172.16.2.101` set, both direct profiles active. Receipt-loss/DML receipt-loss/result-tail-loss/XA receipt-loss fixtures inject plaintext packet truncation, so `OpenReceiptLoss` now skips those tests when TLS is configured (unless `OB_TEST_REQUIRE=1`); they are exercised by a separate plaintext run (the same suite without the two TLS variables).
- The first post-TLS full integration run failed only on those plaintext-only fixture gates; after the skip gate was added, the full TLS run passed. The first plaintext full-suite run under concurrent local load hit `TestMetadataCatalog/mysql` context deadline exceeded (30s test context); an isolated rerun of `TestMetadataCatalog` passed (MySQL 27.03s, Oracle 21.48s), and the full plaintext suite rerun with `-p 1` passed all packages (Go 1.27.4, Windows/amd64).

### Fixture notes and transient observations

- **Oracle `COM_CHANGE_USER` account case**: initial login accepts `appuser@oboracle`, but `ChangeUser` with the lowercase account name fails with server error `600 / OBE-00600 ... -4043 Access denied for user`; the stored uppercase `APPUSER@oboracle` succeeds. The driver sends the configured identity unchanged by design, so the `change_user_dsn_env` / `ChangeUser` caller must use the stored case on this target (documented in [usage](go-driver-usage.md) and [test tool](go-driver-test-tool.md)).
- **First TLS `obtest` run**: 111 pass / 3 fail. `routines-client` failed with a TLS handshake transport error, `cursor-update` with a 10s context deadline exceeded during table setup, and Oracle `change-user` with the lowercase account case above. The two MySQL failures passed on an immediate focused rerun and in the clean full rerun, so they are recorded as non-reproduced transient failures rather than driver defects; that first run coincided with a concurrent full local Go test/lint workload.

### Reproduction

Configure `obtest` targets with `dsn_env`, `change_user_dsn_env` and:

```json
"tls": {"ca_file": "/path/to/ca.pem", "server_name": "172.16.2.101"}
```

For the integration suite set `OB_MYSQL_DSN`, `OB_ORACLE_DSN`, `OB_TEST_TLS_CA` (CA PEM path) and `OB_TEST_TLS_SERVER_NAME`; optional `OB_TEST_TLS_CLIENT_CERT`/`OB_TEST_TLS_CLIENT_KEY` enable mTLS. For the plaintext fixture pass, run the same command with the TLS variables unset.

## Historical detail policy

Per-target scripts, raw reports (`obtest-run-*.json`), probe programs and local logs were kept out of the repository; this record keeps their conclusions, counts and reproduction boundaries. Earlier deleted reports are superseded by the sections above. For current capability status see the [capability matrix](go-driver-capabilities.md), [missing-feature matrix](go-driver-completeness.md) and [compatibility matrix](go-driver-compatibility-matrix.md).
