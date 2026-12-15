# Pending Live Verification Checklist (Execute After Target Recovery)

> **Execution status (updated 2026-12-15)**: §2/§3/§4 were completed on 2026-11-04; on 2026-12-15, the full 72-scenario acceptance run was completed again against the current code and the TLS-enabled `172.16.2.101:2881` (**114 pass / 0 fail / 3 skip / 27 not applicable**), along with the full integration suite (both the TLS and plaintext rounds passed). For positive/negative TLS evidence, see the [live database validation record](live-validation.md). §8 has been updated to reflect the fact that TLS is now available; the remaining unmet items are mTLS/rotation, compression, OBProxy/multiple nodes/OCP, plugins/KDC, the Linux client runtime, and some target-version limitations.

Update date: 2026-11-04. During re-verification on 2026-11-04, the original third direct-connection target (OceanBase 4.4.2.2 dual-mode) began returning `wire: read after 0 bytes: EOF` for any statement (TCP 2881 still accepted connections). The user then confirmed that the **database server was damaged and the recovery time was unknown**; post-recovery re-verification was completed after the server was repaired. This document lists, in order, the verification that still needs to be performed after recovery so that nothing is missed; it contains no DSNs, passwords, or addresses.

## 1. Prerequisites

- Environment variables (set by the user in the local shell and never present in the repository or logs; `Linux environment` refers to the **client** running the driver, not the server operating system):
  - `OB_MYSQL_DSN`: MySQL-mode DSN (`oceanbase://user@host:port/database?compatibilityMode=mysql`)
  - `OB_ORACLE_DSN`: Oracle-mode DSN (`oceanbase://user@host:port/database?compatibilityMode=oracle`)
  - `OB_MYSQL_CHANGE_USER_DSN` / `OB_ORACLE_CHANGE_USER_DSN`: second-identity DSNs, used by the `change-user` scenario (configuration option `change_user_dsn_env`)
  - Optional TLS (applies to the entire integration test run): `OB_TEST_TLS_CA` (path to the CA PEM file; if empty, use the system root certificates), `OB_TEST_TLS_SERVER_NAME` (required when TLS is enabled), `OB_TEST_TLS_CLIENT_CERT` / `OB_TEST_TLS_CLIENT_KEY` (optional mTLS client certificate/key pair; they must be provided together). `obtest`, by contrast, uses the `tls` object in the target configuration (`ca_file`/`server_name`/optional `client_cert_file`/`client_key_file`); see the [test tool guide](go-driver-test-tool.md#configuration) for details.
  - Reference values for this environment: `OB_TEST_TLS_CA=<ca.pem>`, `OB_TEST_TLS_SERVER_NAME=172.16.2.101`; the Oracle second identity must use the uppercase in-database account `APPUSER@oboracle` (`COM_CHANGE_USER` on 4.4.2.2 is case-sensitive with respect to account names).
- Initial connectivity probe (if either check fails, fix the environment first; do not run acceptance directly):

```powershell
go run ./cmd/obtest -config <config.json> -check
```

## 2. Two Registered Scenarios Not Yet Verified Against a Live Database

| Scenario | Expected | Key assertions |
| --- | --- | --- |
| `identifier-length` | pass in both modes | Maximum-length table names (MySQL 64 / Oracle 128 characters) and 128-character column names remain **unchanged character for character** through DDL, bound inserts, queries, and the table/column dictionary; names one character over the limit are rejected with 1059 / 972 |
| `topology-sources` | pass in both modes | The scenario itself does not connect to the database; it only verifies parsing and rejection paths for inline TNS / tnsnames.ora / OCP sources; the harness still probes the target first |

Command:

```powershell
# Only these two scenarios
$cases = '{"targets":[{"name":"mysql","dsn_env":"OB_MYSQL_DSN"},{"name":"oracle","dsn_env":"OB_ORACLE_DSN"}],"timeout":"3m","cleanup_timeout":"90s","cases":["identifier-length","topology-sources"]}'
```

## 3. Three Questions That Must Be Resolved First

1. **Is the MySQL long table name truncated by the dictionary?** During the failure window, one live `identifier-length` run failed at the "table name truncated in the dictionary" assertion; its time window coincided with the onset of server degradation, so it could not be determined. After recovery, run that scenario alone first; if it still fails, compare using plain SQL:
   `SELECT LENGTH(TABLE_NAME),TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA=<current_db> AND TABLE_NAME=<64_char_name>`.
2. **`ALL_COL_PRIVS` privilege column name**: The OceanBase documentation page writes `PRIVILLEGE`, but the `USER_COL_PRIVS`/`DBA_COL_PRIVS` pages and the driver all use `PRIVILEGE`. Run the following with an account that has been granted column privileges:
   `SELECT PRIVILEGE FROM USER_COL_PRIVS WHERE ROWNUM=0` (if it parses, the column name is correct).
3. **Are 0 rows in the privilege dictionary expected?** Implicit privileges on an object are not in the dictionary; use a "second account explicitly granted table/column privileges" to verify that `MetadataTablePrivileges`/`MetadataColumnPrivileges` return non-empty results with the correct grantee/grantable values.

Findings (after the 2026-11-04 recovery): Item 1 is a **wrong assumption in the acceptance scenario itself**, not dictionary truncation—in MySQL mode the server folds table identifiers to lowercase (probe: after creating the 64-character `OBT_LLL…`, `information_schema.TABLES` returned the same 64-character name in lowercase). The scenario has been changed to compare length equality plus case folding, and offline fixtures have been added; the driver itself needs no changes. Item 2 confirmed that the column name is `PRIVILEGE` in both `USER_COL_PRIVS` and `ALL_COL_PRIVS` (`PRIVILLEGE` on that OceanBase documentation page is a typo); the owner column in `ALL_COL_PRIVS` is `OWNER`, while `ALL_TAB_PRIVS` uses `TABLE_SCHEMA`, consistent with the driver's projection. Item 3 was verified after creating a second identity with SYS: a table-level `GRANT SELECT` returns non-empty rows in the grantee account's `USER_TAB_PRIVS`, with correct grantor/grantee/grantable; both column-level grant syntaxes are rejected by 4.4.2.2 Oracle mode (OBE-00969 / OBE-00900), so `USER_COL_PRIVS` is always empty—this is a **server-side lack of support for column-level grants**, not a driver gap; it was also observed that `ALL_TAB_PRIVS` on this target shows only the current session's own grant rows, and cross-user verification should use the grantee account's `USER_*` views.

## 4. Full Regression

```powershell
go run ./cmd/obtest -config <config.json> -report <nonexistent-path>.json
```

Expected: **72 scenarios × 2 targets = 144 items → 114 pass / 0 fail / 3 skip / 27 not applicable** (MySQL 55/0/2/15; Oracle 59/0/1/12). The skips are target-side rejections: MySQL XA suspend/join 1398, Oracle NCLOB 902.

**Actual (after the 2026-11-04 recovery)**: The first full run produced 111/1/5/27; the only failure was `mysql-direct identifier-length` (a wrong case assumption in the scenario, see §3 question 1). After fixing the scenario, a full rerun achieved **112 pass / 0 fail / 5 skip / 27 not applicable**. A second identity (`OBGO_SECOND` / `obgo_second`, credentials passed only via environment variables) was then created with SYS/root and `change_user_dsn_env` was configured; a full rerun achieved **114 pass / 0 fail / 3 skip / 27 not applicable**, with `change-user` passing in both modes.

## 5. Cleanup Confirmation

All acceptance objects are created with the unique prefix `OBT_OFFLINE_*` and dropped at the end of the scenario; after recovery, run the following once:

```sql
-- Run separately in each mode; the result should have 0 rows
SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_NAME LIKE 'OBT\_OFFLINE\_%';
SELECT VIEW_NAME FROM information_schema.VIEWS WHERE VIEW_NAME LIKE 'OBT\_OFFLINE\_%';
-- Oracle mode
SELECT OBJECT_NAME,OBJECT_TYPE FROM USER_OBJECTS WHERE OBJECT_NAME LIKE 'OBT\_OFFLINE\_%';
```

## 6. Documents to Update After Completion

- [Third direct target re-verification](live-validation.md): rerun results and new baseline.
- [Test tool guide](go-driver-test-tool.md): scenario table counts and the "registered / live-verified" terminology.
- [Development progress](go-driver-development-progress.md): new entries and implementation/acceptance counts.
- [Gap matrix](go-driver-completeness.md): V07 row and acceptance-related conclusions.

## 7. Minimal 30-Minute Verification Sequence After Recovery

After the target recovers, execute in this order to reach a releasable conclusion (stop and record at the first failure):

| # | Step | Command/Action | Estimated |
| --- | --- | --- | --- |
| 1 | Configuration and connectivity | `go run ./cmd/obtest -config <config.json> -check` | 1 min |
| 2 | Two pending scenarios | See the command in §2 | 2 min |
| 3 | Full regression | See the command in §4; expected 114/0/3/27 | 5 min |
| 4 | Check the three questions | See the three SQL queries/scenarios in §3 | 5 min |
| 5 | Confirm residual cleanup | See the queries in §5; should return 0 rows | 2 min |
| 6 | Update documentation | See §6 | 10 min |

If `identifier-length` in step 2 still fails and the plain SQL comparison in §3 question 1 shows that the table name is truncated, treat it as a **driver defect**: fix the `MetadataTables` query, add offline tests first, and then rerun steps 2 and 3.

## 8. After Enabling TLS on the Target: Completed / Still Not Possible (Updated 2026-12-15)

**Conclusion: `172.16.2.101:2881` has TLS enabled, and basic positive/negative TLS acceptance is complete; the driver does not need to be rewritten for TLS, but mTLS and certificate rotation still require a new client certificate/drill case.**

| Completed (2026-12-15) | Description |
| --- | --- |
| Basic TLS positive acceptance | The `tls` object in `obtest` and `OB_TEST_TLS_CA`/`OB_TEST_TLS_SERVER_NAME` in the integration tests; MySQL/Oracle dual mode, admin and business accounts, CA + IP SAN verification, TLS 1.3, client minimum TLS 1.2 |
| Basic TLS negative acceptance | An incorrect `ServerName` is rejected by x509 hostname verification; the server does not require TLS, and plaintext connections without `TLSConfig` still work |
| Full functional acceptance over TLS | 72 scenarios **114/0/3/27**; `change-user` passes in both modes (the Oracle second identity uses `APPUSER@oboracle`) |
| Full integration suite over TLS | Passes all packages with `OB_TEST_TLS_CA/OB_TEST_TLS_SERVER_NAME` enabled; **plaintext injection fixtures** such as receipt-loss / trailing result loss are automatically skipped in TLS rounds, so a separate plaintext round without TLS is required (passed on 2026-12-15) |
| Still unsupported by the current endpoint | `compression=required` still returns `unsupported capability: compression` |

| Still Not Possible (Requires Other Deployments/Agreements) | Reason |
| --- | --- |
| mTLS live positive/negative acceptance, certificate rotation drill | No client certificate has been issued; the server currently does not require client certificates either. Local certificate peers cover the mechanism, but evidence from a real certificate chain is missing |
| ENV02 required compression, ENV03 ODP/multiple nodes/OCP, ENV04 plugins/KDC, B21 proxy re-authentication | The corresponding endpoints/control plane/plugins are missing; the proxy re-authentication limitation on 4.4.2.2 remains |
| Linux-side subitems of D28/D30/D31/D32 | Requires a **client** Linux runtime (Unix socket/VC/system GSSAPI) |
| U01–U03 native RECORD/ANYDATA/locator, B19 named time zones, B22 optimizer timeout | Requires a newer target version or target-side optimizer/configuration changes; not TLS or something that can be changed now |

For the release policy and driver behavior, see [compatibility matrix §0](go-driver-compatibility-matrix.md#0-server-side-unavailable-verification-release-boundary) and [gap matrix release readiness assessment](go-driver-completeness.md#release-readiness-assessment).
