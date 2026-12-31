# Changelog

Notable changes to `github.com/cocosip/go-oceanbase`. Releases are git tags on
the module root, so a consumer pins one with `go get
github.com/cocosip/go-oceanbase@<version>`.

## v0.5.1 — 2026-12-31

### Added

- **Acceptance scenarios.** `cmd/obtest` adds `collation`, `create-database`, `read-timeout` and `skip-version-probe` (76 scenarios total), with offline regression helpers for timeout classification, collation expectations, fixture names, the skip-version-probe workflow and configuration-spec coverage for TLS cloning, transport addresses and session identifiers.
- **Live validation.** A 2026-12-30 run of the current source passed all 76 scenarios on four targets (direct TLS and ODP, both modes): 240 pass / 0 fail / 6 skip / 58 not applicable. Previously compiled-only `TestCreateDatabaseSessions`, `TestReadTimeoutSessions`, `TestSessionCollation` and `TestVersionProbeSessions` passed live, and a Go `ob20=required` session through ODP negotiated `OceanBase 2.0` with the configured `zlib:6` backend.

### Changed

- Documented that ODP administration sessions (`root@proxysys`) are outside the driver's tenant-SQL scope: driver initialization rejects them and `obclient` on the ODP host remains the supported management path.
- Clarified in the README and driver documents that OceanBase's MySQL and Oracle compatibility modes use OceanBase's own wire protocol; "Oracle" refers to Oracle compatibility mode, not Oracle Net/OCI/TNS protocol.
- Moved the changelog to `docs/changelog.md` (lowercase name) and kept the README link current.

### Fixed

- Bound streamed parameter commands on explicit `user@tenant#cluster` routes
  with negotiated OB20. ODP 4.4.1.0 closed MySQL sessions or returned
  mismatched Oracle replies with large pieces. The smaller pieces reduce the
  maximum payload under the existing 1,024-piece limit. See [ODP usage](go-driver-usage.md#odp-4410).
- Give metadata dictionary probes independent deadlines. Exercise proxy
  tracing with OB20 explicitly required. Bound the lifetime of interrupted
  test transactions and check cancellation inside a transaction.

### Build

- Unified the CI/CD workflow: CGO-disabled unit tests on Linux amd64/arm64,
  Windows and macOS, a dedicated Linux `-race` job, a five-target CGO-free
  cross-build matrix, a coverage floor and PR protocol-peer benchmarks, while
  keeping native GSSAPI/OBProxy fixture checks. Tag releases are gated on Linux
  test/lint/race/build and escape `@` mentions in generated notes.

### Documentation

- Aligned README, architecture, usage, capability, completeness,
  compatibility-matrix, acceptance-tool and live-validation documents with the
  current source, including the 76-scenario registry and the 2026-12-30
  direct-TLS/ODP baseline.
- Removed development-stage wording from the acceptance tool guide and the
  completeness matrix, retaining only current verification state and
  boundaries.

### Verification boundaries

- [Live validation](live-validation.md) covers direct TLS and single-node
  ODP in both modes. Use `ob20=off` on this proxy for local import and large
  client-prepared scripts. An autocommit write can persist after client timeout.
- Client-side classic compression, mTLS and rotation, multi-node failover,
  OCP, vendor plugins/KDC and Linux native transports remain unverified.
  The existing XA, NCLOB and proxy reauthentication restrictions still apply.

## v0.5.0 — 2026-12-22

### Changed

- **Breaking: Go 1.27 minimum.** The module now requires Go 1.27.0. Package
  documentation, README, architecture, usage, benchmark, acceptance-tool,
  compatibility and completeness documents now state the Go 1.27 baseline;
  historical benchmark samples retain their original Go 1.25/1.26 labels.

### Build

- Updated GitHub Actions unit, lint, benchmark and CodeQL workflows to install
  Go 1.27.x.
- Rechecked dependencies with `go get -t -u`; direct dependencies are already
  at their latest versions, and `go mod tidy` leaves `go.sum` clean.

### Documentation

- Added `docs/changelog.md` covering releases v0.1.0 through v0.4.2, linked it from
  the README, and removed stale dependency pins from the architecture design.

### Verification boundaries

- Unverified deployment combinations (not missing Go features): mTLS client
  certificates and certificate rotation, required compression (the target does
  not advertise `CLIENT_COMPRESS`), OBProxy/multi-node/OCP, plugins/KDC,
  Oracle-mode proxy re-authentication on 4.4.2.2 (rejected explicitly), and Linux
  client transports (Unix socket/shared memory/OBProxy VC/system GSSAPI).
  Basic TLS, including CA/hostname verification, is live-validated.
- Server-rejected shapes on the designated OceanBase 4.4.2.2 target (category
  B, including MySQL XA SUSPEND/JOIN 1398 and Oracle NCLOB 902) are reported as
  explicit boundaries in the compatibility matrix, not missing driver
  features. See `docs/go-driver-completeness.md` and
  `docs/go-driver-compatibility-matrix.md`.

## v0.4.2 — 2026-12-17

### Fixed

- **Bounded COMMIT with configurable `CommitTimeout`.** `Limits.CommitTimeout`
  and DSN `commitTimeout` bound the COMMIT exchange, defaulting to 10 seconds.
  COMMIT honors an earlier transaction-context deadline or cancellation; a
  timeout discards the session and reports `ErrCommitUnknown` joined with
  `context.DeadlineExceeded`. Covered by
  `TestCommitTimeoutWhenTransactionContextDetached` and the timeout
  default/DSN tests.

### Documentation

- Removed the obsolete development-plan, development-progress and pending
  live-verification documents and pointed the remaining documents at the live
  validation record and compatibility matrix.

### Build

- `.gitattributes` enforces LF endings for Go module files so
  `go mod tidy -diff` stays stable on Windows.

## v0.4.1 — 2026-12-15

### Added

- **TLS acceptance targets.** `obtest` targets accept an optional `tls` object
  (`ca_file`, `server_name`, `client_cert_file`, `client_key_file`) for the
  programmatic `Config.TLSConfig` a DSN cannot carry. Integration tests enable
  TLS through `OB_TEST_TLS_CA` / `OB_TEST_TLS_SERVER_NAME` (optionally
  `OB_TEST_TLS_CLIENT_CERT` / `OB_TEST_TLS_CLIENT_KEY`) and skip plaintext-only
  fault-injection fixtures. The 2026-12-15 TLS direct-target validation
  reached 114 pass / 0 fail / 3 skip / 27 not applicable.

### Changed

- Documentation is now fully in English; the obsolete continuation handoff
  document is removed.

### Build

- Updated `golang.org/x/net` to v0.65.0, `golang.org/x/sys` to v0.51.0 and
  `golang.org/x/text` to v0.45.0.

## v0.4.0 — 2026-11-23

### Changed

- **Breaking: compatibility mode API renamed.** `Config.Mode`, `oceanbase.Mode*`
  and `ErrModeMismatch` became `Config.CompatibilityMode`,
  `oceanbase.CompatibilityMode*` and `ErrCompatibilityModeMismatch`; DSN
  `?mode=` became `?compatibilityMode=` (`auto`, `mysql`, `oracle`,
  case-insensitive). The server still decides the actual mode, and an explicit
  constraint that disagrees fails during authentication.

## v0.3.1 — 2026-11-19

### Fixed

- **Overloaded login retry and failed-cleanup retirement.** Login-phase
  SQLSTATE class 08 tries the next endpoint (classes 28/42 stay terminal);
  `Engine.Close` discards the transport even when statement cleanup fails; a
  pre-send `COM_STMT_CLOSE` failure marks the operation dirty so the server
  handle is freed.
- **Connector/J alignment for batch, cursor and cleanup.** Array binding
  accepts the autocommit OK status bit and rejects only shape flags; the
  mutation statement closes before retirement; cleanup errors propagate from
  ping, prepared, output and statement-close paths; `CancelAttempt.Finish` is
  idempotent and rejects non-positive `MaxAttempts`; trace context and CLOB
  character decoding, routing-order caching, shared parameter budgets and
  named-argument binding are aligned. Regression tests cover sensitive cursor
  refresh, bare cursor keys and cancel idempotency.

### Changed

- Evidence tags `[G01]`–`[G10]` in the architecture document became
  `[E01]`–`[E10]`, leaving `G` for client-gap IDs; validation-set and
  pending-item namespaces are documented separately.

### Build

- Updated `golang.org/x/sys` to v0.50.0, `golang.org/x/text` to v0.44.0 and
  `golang.org/x/net` to v0.63.0, and removed stale `go.sum` entries.

## v0.3.0 — 2026-11-04

### Added

- **Strict character sets.** Adds exact OceanBase mappings, handshake IDs and
  result collations for SJIS, Big5, GB2312, EUCKR, DEC8, TIS620 and UTF16LE,
  and for CP850, HP8, MACROMAN, SWE7, UJIS, CP932 and EUCJPMS. Invalid
  sequences and lossy Unicode aliases are rejected (SWE7 cannot encode
  tenant-qualified identities).
- **Native complex type coverage.** Named BLOB/CLOB member content, named
  OBJECT text result decoding with descriptors, named complex client
  constructors, UROWID parameter identity and typed NULLs, system XMLTYPE
  string results, and native temporal/national complex inputs.
- **Execution options.** Opt-in `EmulateUnsupportedPstmts` 1295 fallback
  (also for explicit `sql.Stmt`) and bounded client multi-statement LongData
  streams.
- **Acceptance coverage.** 23 new database acceptance scenarios (view DML,
  identifier limits, topology sources, metadata dictionaries, type families,
  charset, spatial and scalar boundaries), for 72 registered scenarios in
  total, plus capability and missing-feature matrices.

### Changed

- **Breaking: Java/JDBC scope dropped.** `RewriteJDBCEscapes` and the
  `jdbc-escapes` scenario are removed; Java Connector/J sources remain
  protocol evidence only and no longer define capabilities, options or
  contracts.
- Long-data capacity was raised within the 1024-piece protocol limit; input
  beyond that limit is rejected before sending.

### Fixed

- XMLTYPE row loss on OceanBase 4.4.2.2 is avoided by disabling the optional
  combined optimization; parameterized builtin fields and ownerless SDO
  metadata are normalized. Long Oracle strings containing NUL are preserved.

## v0.2.0 — 2026-10-29

### Added

- **Case-insensitive DSN option names.** Query keys are normalized to their
  canonical names; duplicate names after case folding are rejected, while
  values keep their original case and characters.

### Fixed

- **Unstarted-command, routing, cache and release defects.** A new `Unsent`
  helper classifies refusals before any write so COMMIT and XA prepare no
  longer report an unstarted command as commit-unknown; closing a never-begun
  statement no longer discards the connection; bare ADDRESS entries under TNS
  DESCRIPTION are accepted; the process-local zone is rejected by
  `SessionTimeZone`; a cache eviction failure releases the newly prepared
  statement; the masked password buffer is zeroed.
- **Synchronized sessions and statement cache reuse.** Valid FETCH errors keep
  synchronized sessions, malformed ERR packets are rejected, server errors
  decode before native GSS processing, login charsets are validated early,
  and caches survive session-neutral text queries. Ambiguous `ANSI_QUOTES` SQL
  invalidates cached statements before database switches.
- Centralized the `addressDescription` option and removed dead APIs.

### Build

- CI compiles `gssapi` and `obproxy` build-tagged code and runs native ABI
  fixtures; release prerelease classification is derived from the tag
  case-insensitively.

## v0.1.6 — 2026-10-26

### Fixed

- **Oracle zoned timestamps with `ParseTime`.** Returns `time.Time` and matching
  metadata for Oracle TZ/LTZ when ParseTime is enabled; specialized timestamp
  scanners accept `time.Time`; cross-mode temporal coverage is extended.

### Build

- Simplified CI checks and reused the validated release workflow.

## v0.1.5 — 2026-10-26

### Fixed

- **MySQL time parameters truncate to microseconds.** Ordinary `time.Time`
  parameters truncate sub-microsecond digits in MySQL while Oracle retains
  nanoseconds; datetime ranges are validated after timezone conversion.

### Build

- Added Go module dependency files and removed unused checksums.

## v0.1.4 — 2026-10-24

### Fixed

- **Oracle binary double parameter support.** Restores the DOUBLE type and zero
  flags, requests the JDBC binary-double capability and removes the invalid
  type 257 array remapping. Live value readbacks cover both modes.

## v0.1.3 — 2026-10-23

### Fixed

- **Oracle float64 range in parameter binding.** Preserves the full float64
  range instead of letting parameter binding truncate it.

## v0.1.2 — 2026-10-23

### Fixed

- **Oracle byte bindings and prepared RETURNING metadata.** Ordinary byte
  inputs encode as hex VARSTRING with separate LOB and message limits;
  standalone DML RETURNING outputs are reconciled.

## v0.1.1 — 2026-10-22

### Added

- **MySQL compatibility profiles and pinned connector identities.** Validated
  MySQL 5/8 client profiles are selectable through typed configuration and
  DSNs and are preserved through result decoding, metadata, cursors and
  snapshots. Oracle formatting is isolated and binary temporal column
  precision honored; OceanBase version parsing is independent of
  MySQL-compatible prefixes.

### Changed

- **Breaking: MySQL profile 5 is the default and omits TIME fractions.** Use
  `compatibleMysqlVersion=8` to retain fractions. Connectors reject changes to
  the login user or proxy identity while allowing password rotation.

### Fixed

- Aligned OceanBase version checks and restored integration coverage.

## v0.1.0 — 2026-10-21

First release: pure-Go `database/sql` driver for OceanBase in MySQL and Oracle
compatibility modes, including native protocol framing, TLS, authentication
plugins, text and binary query paths, prepared statements, transactions and
savepoints, cursors, LOBs, complex types, batches, metadata, XA,
routing/discovery, platform transports and diagnostics. Live acceptance covers
OceanBase 4.4.2.2 in both modes; see `docs/live-validation.md`.
