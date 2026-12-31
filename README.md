# go-oceanbase

A Go `database/sql` driver for OceanBase in MySQL and Oracle compatibility modes. Use the standard library for queries, prepared statements and transactions, and the same `oceanbase` package for batch execution, LOBs, cursors and XA.

**Protocol model:** OceanBase's MySQL and Oracle compatibility modes are tenant-level SQL/type/PL compatibility modes over OceanBase's own wire protocol (a MySQL-compatible base plus OceanBase extensions such as commands 161/162, type codes 160/163/210/211, OB20, checksums and full-link trace). Oracle mode does not use Oracle Net/OCI/TNS protocol. In this repository, "Oracle" means OceanBase's Oracle compatibility mode; "Oracle native" means OceanBase's Oracle-mode native wire type/extension, not Oracle protocol. TNS/DESCRIPTION support is address-descriptor parsing only.

**Status: release candidate.** OceanBase 4.4.2.2 was tested in both compatibility modes over verified direct TLS and through a single ODP 4.4.1.0 listener. For this ODP version, use `ob20=off` for local file import and large client-prepared SQL. See the [deployment guidance](docs/go-driver-usage.md#odp-4410) and [compatibility matrix](docs/go-driver-compatibility-matrix.md).

The [live validation record](docs/live-validation.md) records passing direct MySQL/Oracle 4.4.2.2 scenarios, TLS verification, protocol/failure-shape corroboration from Connector/J 2.4.14, and deployment validation boundaries. See [docs/changelog.md](docs/changelog.md) for release history. Licensed under [MIT](LICENSE).

## Requirements

- Go **1.27 or later**.
- An OceanBase endpoint in MySQL or Oracle compatibility mode, reached directly or through OBProxy.
- The core driver builds without cgo. Optional system authentication and platform transports have additional requirements described in the [architecture](docs/go-driver-architecture-design.md).

## Installation

```sh
go get github.com/cocosip/go-oceanbase
```

## Quick start

Set `OB_ADDR` to your endpoint, such as `127.0.0.1:2881`, and supply `OB_USER`, `OB_PASSWORD` and `OB_DATABASE` through your application environment. This example uses MySQL compatibility mode:

```go
package main

import (
	"context"
	"database/sql"
	"log/slog"
	"os"
	"time"

	"github.com/cocosip/go-oceanbase"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	connector, err := oceanbase.NewConnector(oceanbase.Config{
		Addr:              os.Getenv("OB_ADDR"),
		User:              os.Getenv("OB_USER"),
		Password:          os.Getenv("OB_PASSWORD"),
		Database:          os.Getenv("OB_DATABASE"),
		CompatibilityMode: oceanbase.CompatibilityModeMySQL,
		Logger:            logger,
	})
	if err != nil {
		panic(err)
	}
	db := sql.OpenDB(connector)
	defer func() { _ = db.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		panic(err)
	}
	var answer int
	if err := db.QueryRowContext(ctx, "SELECT ?", 42).Scan(&answer); err != nil {
		panic(err)
	}
	logger.Info("query completed", "answer", answer)
}
```

`NewConnector` validates and snapshots configuration; `PingContext` establishes a connection. A named import registers the `oceanbase` driver, so no additional blank import is needed. Reuse the `*sql.DB` pool and configure its connection limits for your deployment. A nil `Logger` keeps the driver silent.

Applications can also import [`config`](config), [`types`](types), [`dberrors`](dberrors), [`metadata`](metadata), and [`obproxy`](obproxy) directly for their public models and helpers. The root package retains aliases for those contracts, so existing `oceanbase.Config`, value, error, and metadata names remain usable. Driver registration and connection-bound operations stay in the root package; `internal` packages are implementation details.

For Oracle compatibility mode, use `CompatibilityModeOracle` and `SELECT ? FROM dual`. `CompatibilityModeAuto` (or omitting `CompatibilityMode`, or `compatibilityMode=auto`) accepts and pins whatever mode the server reports, which is always MySQL or Oracle; it does not translate SQL dialects.

### DSN configuration

`sql.Open("oceanbase", dsn)` also supports URL-style connection strings:

```text
oceanbase://app%40tenant:password@127.0.0.1:2881/demo?compatibilityMode=mysql
oceanbase://app%40tenant:password@127.0.0.1:2881/?compatibilityMode=oracle
```

These are placeholders. URL-escape credentials (`%40` represents `@`), or use `Config` to avoid constructing credential-bearing URLs. Supported DSN option names ignore case; duplicate names after case folding are rejected, while `compatibilityMode` values are case-insensitive (`auto`, `mysql`, `oracle`). DSNs reject unknown options and option names borrowed from other drivers. See the [usage guide](docs/go-driver-usage.md) for supported configuration.

Configure `TLSConfig` with trusted CAs and a server name when encryption is required; leaving it nil does not enable TLS. Use a context for each operation. Network timeouts or an uncertain commit outcome do not make writes safe to replay.

## Capabilities

| Area | APIs and behavior |
| --- | --- |
| Standard SQL | `database/sql` queries, prepared statements, transactions and multiple result sets |
| Parameters and types | Positional parameters in both modes, Oracle named parameters, OUT/INOUT, exact numeric and temporal types |
| Batch execution | `ExecBatch` with per-input status and the actual execution strategy |
| Large and complex values | Table BLOB access in both modes; OceanBase Oracle-mode LOBs, objects and collections (OceanBase protocol extensions, not Oracle Net/OCI) |
| Cursors and metadata | Explicit cursor resources and metadata queries through the public root package |
| Distributed transactions | XA branch operations on a pinned session; the application supplies the durable coordinator |
| Connectivity | TLS, caller-supplied credentials and logging, routing/discovery and platform-specific transports |

Availability depends on compatibility mode, server version, negotiated capabilities and platform. The [compatibility matrix](docs/go-driver-compatibility-matrix.md) records those boundaries. Resource APIs require a pinned `*sql.Conn` or `*sql.Tx`; close rows and resources before releasing their session.

## Deployment-dependent verification boundaries

These are deployment boundaries, not missing Go features. The driver reports them explicitly instead of simulating success. The [compatibility matrix §0](docs/go-driver-compatibility-matrix.md#0-server-side-unavailable-verification-release-boundary) records the exact evidence.

| Combination | Why it is unverified | Driver behavior |
| --- | --- | --- |
| TLS / mTLS | TLS is enabled on `172.16.2.101:2881` and verified live with CA + hostname/IP SAN in both modes (admin and business accounts; wrong server name rejected). mTLS and certificate rotation remain unverified because no client certificate was issued. The endpoint also still accepts plaintext | Plaintext unless `TLSConfig` is set; configure trusted CAs and `ServerName`; certificate and mTLS logic also covered by local peer tests |
| ODP administration (`root@proxysys`) | ODP management sessions are not OceanBase tenant sessions: initialization's `ob_version()` probe returns 1235, and with `skipVersionProbe=true` the transaction-state check rejects the proxysys OK status | Use `obclient` on the ODP host for `SHOW PROXYCONFIG` / `SHOW PROXYSESSION`; the driver targets tenant SQL sessions and does not claim ODP administration support |
| Compression | Neither endpoint advertises `CLIENT_COMPRESS` | `compression=required` fails explicitly. Backend zlib is independent of client framing |
| OBProxy, multi-node, OCP | Single-node ODP on 2883 was tested in both modes. It does not offer client TLS | Multi-node failover, discovery and OCP remain unverified |
| Plugin / KDC | No vendor plugin runtime or KDC is deployed | No per-plugin support is claimed |
| B21 Oracle-mode ProxyUser reauthentication | 4.4.2.2 does not apply the proxy target on `COM_CHANGE_USER` | The driver rejects the proxy target on this version instead of reporting a false success |
| Linux client transports | The local client host is Windows without WSL or Docker | Core driver builds without cgo; Unix socket/shared memory/VC/GSSAPI paths unverified |

## Benchmarks

`BenchmarkDriver` covers 18 scenarios over one physical connection to an in-process `net.Pipe` protocol peer. It connects to no database, so **ns/op is not database latency**; timings include `database/sql`, the driver, peer response construction, protocol I/O and result assertions. The full methodology, all samples and resource checks are in the [benchmark guide](docs/go-driver-benchmarks.md).

Historical Go 1.26.0 sample, Windows/amd64, Intel Core i5-9400 @ 2.90GHz, GOMAXPROCS=6, 100 operations × 3 samples, median:

| Scenario | MySQL ns/op | Oracle ns/op |
| --- | --- | --- |
| crud | 140,431 | 133,644 |
| prepare-per-call | 81,428 | 91,360 |
| prepare-reuse | 19,949 | 27,104 |
| cache-hit | 26,670 | 29,375 |
| batch-multisend (8 rows) | 208,289 | 216,202 |
| batch-rewrite / array-binding (8 rows) | 157,059 | 96,715 |
| lob (16 KiB BLOB) | 352,196 | 102,149 |
| fetch (32 values) | 278,709 | 319,728 |

Reproduce the benchmark with Go 1.27 (the table above is the historical Go 1.26.0 sample):

```sh
GOTOOLCHAIN=go1.27.0 go test . -run '^$' -bench '^BenchmarkDriver$' -benchmem -benchtime=100x -count=3
```

Performance pass/fail thresholds are intentionally not defined. Live database throughput, TLS/compression and multi-connection load are not covered by these samples.

## Documentation

| Document | Contents |
| --- | --- |
| [Usage guide](docs/go-driver-usage.md) | Configuration, TLS, queries, ownership, errors and examples |
| [Capability matrix](docs/go-driver-capabilities.md) | Current Go driver capabilities and support boundaries |
| [Feature gaps and limitations](docs/go-driver-completeness.md) | Driver gaps separated from server, permission, environment and verification limits |
| [Compatibility matrix](docs/go-driver-compatibility-matrix.md) | Feature support, conditions and verification status |
| [Architecture](docs/go-driver-architecture-design.md) | Public contracts, protocol design and package boundaries |
| [Benchmarks](docs/go-driver-benchmarks.md) | Local protocol-peer scenarios, commands, samples and limitations |
| [Live validation record](docs/live-validation.md) | Merged live-database evidence, current baseline and dated results |
| [Acceptance tool](docs/go-driver-test-tool.md) | Configure and run the standalone `obtest` database suite |
| [Changelog](docs/changelog.md) | Release history and notable changes |

## Examples and database acceptance

- [Comprehensive example](examples/usage/main.go): queries, transactions, prepared statements, batch execution, procedures, multiple results, LOBs, complex types and cursors.
- [XA example](examples/xa/main.go): start, end and roll back a branch on a pinned session.
- [Standalone acceptance tool](docs/go-driver-test-tool.md): 76 configured scenarios with fixture creation, cleanup and JSON reporting. Build with `go build -o bin/obtest ./cmd/obtest` (use `bin/obtest.exe` on Windows).

The examples and acceptance suite require an explicitly configured test database. The comprehensive example creates, modifies and drops temporary tables, procedures and types. Read the usage guide before running it. Compilation and offline tests do not establish live database compatibility.

## Development checks

```sh
go build ./...
go test ./... -count=1
go vet ./...
golangci-lint run
golangci-lint run --build-tags=integration
go test -tags=integration ./... -run '^$' -timeout 1m
go run ./cmd/obtest -list
```

The integration command compiles the database tests without running them. `obtest -list` lists scenarios without connecting. See the [acceptance tool guide](docs/go-driver-test-tool.md) for live runs and the [benchmark guide](docs/go-driver-benchmarks.md) for offline performance measurements.

### GitHub Actions

[CI](.github/workflows/ci.yml) runs on pushes to `master`, `main` and `develop`, on `v*` tag pushes, on pull requests and on manual dispatch:

- Go 1.27 unit tests with `CGO_ENABLED=0` on Linux amd64/arm64, Windows and macOS (hosted arm64). Linux amd64 also collects coverage, enforces the workflow's coverage floor, compiles integration tests without a database, and runs the PR protocol-peer benchmarks.
- Build, vet and unit tests on every platform runner; a separate Linux job runs `go test -race ./...` with `CGO_ENABLED=1`.
- A CGO-free cross-build matrix covering `linux/amd64`, `linux/arm64`, `windows/amd64`, `darwin/amd64` and `darwin/arm64`.
- Native GSSAPI and OBProxy ABI fixtures on Linux (build) and Linux/Windows (tests) under the `gssapi`, `gssapitest`, `obproxy` and `obproxytest` tags.
- One Linux lint pass covering ordinary and integration-tagged sources. Formatting, module files and workflow syntax are checked in the same job.

Coverage artifacts are retained for 14 days; benchmark artifacts for 30 days. Superseded automatic runs are canceled, while manual CI runs are not. [CodeQL](.github/workflows/codeql.yml) scans on push/tag/PR, weekly and on manual dispatch; [Dependabot](.github/dependabot.yml) checks Go modules and Actions weekly. Dependency updates must retain the Go 1.27 minimum.

On a `v*` tag push, CI calls the reusable [release workflow](.github/workflows/release.yml) only after the deterministic Linux gates (`test`, `lint`, `race` and cross-build) succeed. The platform matrix runs on every PR and push but is not a release dependency, so hosted-runner availability cannot block a tag release. Publishing generates release notes and creates a source release without rerunning builds or tests. CodeQL remains an independent workflow and is not a release dependency.

Dedicated fuzz campaigns, Linux/386 checks, extended stability runs and live database acceptance run outside routine CI. Their tests and local commands remain available; ordinary unit tests still run fuzz seeds and the default resource checks. Live integration requires explicit database configuration and `OB_TEST_REQUIRE=1`; routine CI does not read database credentials. `-race` runs in its own Linux job with `CGO_ENABLED=1`.

Workflow definitions and local results are not evidence of successful remote execution. Live OceanBase/OBProxy acceptance, platform coverage and race results remain subject to the evidence recorded in the [live validation record](docs/live-validation.md) and [compatibility matrix](docs/go-driver-compatibility-matrix.md).
