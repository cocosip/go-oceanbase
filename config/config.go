package config

import (
	"context"
	"crypto/tls"
	"log/slog"
	"net"
	"strings"
	"time"

	"github.com/cocosip/go-oceanbase/internal/configspec"
)

const configDatabaseField = "Database"

// CompatibilityMode identifies an OceanBase tenant compatibility mode:
// CompatibilityModeMySQL or CompatibilityModeOracle.
//
// CompatibilityModeAuto is the zero value. It is not a server mode: in Config
// and DSN it means "no constraint", and the driver accepts whichever mode the
// authenticated session reports. A session never reports
// CompatibilityModeAuto.
type CompatibilityMode uint8

// Compatibility modes. CompatibilityModeAuto means no constraint and is only
// valid in Config or DSN; the authenticated session supplies the actual mode.
const (
	CompatibilityModeAuto CompatibilityMode = iota
	CompatibilityModeMySQL
	CompatibilityModeOracle
)

// RowsAffectedMode selects matched or changed UPDATE counts.
type RowsAffectedMode uint8

// UPDATE count policies; Oracle compatibility mode requires MatchedRows.
const (
	MatchedRows RowsAffectedMode = iota
	ChangedRows
)

// ResetMode selects the session reset policy used by database/sql.
type ResetMode uint8

// Session reset policies.
const (
	ResetManaged ResetMode = iota
	ResetFull
)

// PrepareMode selects the parameterized execution strategy.
type PrepareMode uint8

// Preparation strategies. Client interpolation is always explicitly selected.
const (
	PrepareServer PrepareMode = iota
	PrepareClient
)

// Limits bounds protocol messages, materialization and cleanup. Zero uses defaults.
type Limits struct {
	MaxMessageBytes int64
	MaxLOBBytes     int64
	FetchSize       int
	MaxResultItems  int
	CleanupTimeout  time.Duration
	// CommitTimeout bounds the COMMIT exchange; zero uses 10 seconds.
	CommitTimeout time.Duration
}

// SessionOptions describes the initial session baseline.
type SessionOptions struct {
	// SkipVersionProbe omits ob_version() during initialization; default false.
	// Version-dependent features stay disabled or unsupported when the version is unknown.
	SkipVersionProbe bool
	// ParseTime converts dates/timestamps to time.Time, using Location for unzoned/LTZ values.
	// Zoned timestamps retain their explicit offset; invalid or ambiguous times fail.
	ParseTime bool
	// CompatibleMysqlVersion selects MySQL 5 or 8 client result and conversion semantics; zero defaults to 5.
	CompatibleMysqlVersion int
	// Charset encodes SQL and handshake user/database names; default utf8mb4.
	Charset string
	// Collation optionally selects a MySQL-mode collation for Charset; empty uses its default.
	Collation string
	NCharset  string
	Location  *time.Location
	// Variables uses integer literals for decimal int64/uint64 input when the
	// variable's current result metadata is numeric. Other values are quoted.
	Variables map[string]string
	InitSQL   []string
}

// Config is copied by Normalize and oceanbase.NewConnector. A nil Logger produces no driver logs.
type Config struct {
	// Network defaults to tcp; unix, pipe and sharedmemory use Addr as the IPC endpoint.
	// Named pipe addresses must be valid UTF-8 to preserve their Windows UTF-16 identity.
	// Shared memory allocation waits for the server's uncorrelated answer even after cancellation;
	// an unresponsive server can exceed the connection timeout in that phase.
	// DialContext receives the selected network and address without TLS exemptions.
	// It can use net.Dialer and net.TCPConn to configure TCP before returning the raw transport.
	Network  string
	Addr     string
	User     string
	Password string
	// ProxyUser is an Oracle proxy-login target, separate from the authenticating User.
	// Empty disables proxy login. Credentials callbacks replace all three identity fields.
	ProxyUser string
	Database  string
	// CompatibilityMode constrains the tenant mode detected during
	// authentication. CompatibilityModeAuto accepts either mode; an explicit
	// mode fails the connection on mismatch and rejects impossible
	// mode-specific options during configuration validation.
	CompatibilityMode CompatibilityMode
	Logger            *slog.Logger
	Diagnostics       DiagnosticOptions
	TLSConfig         *tls.Config
	// ConnectTimeout bounds connection setup; zero uses 10 seconds, negative values fail.
	ConnectTimeout time.Duration
	// DialContext returns a raw transport. Nil and typed-nil connections are rejected.
	// A non-nil connection returned with an error is closed by the driver.
	DialContext      func(context.Context, string, string) (net.Conn, error)
	Credentials      func(context.Context) (Credentials, error)
	Auth             AuthOptions
	Session          SessionOptions
	Protocol         ProtocolOptions
	Execution        ExecutionOptions
	Routing          RoutingOptions
	Discovery        DiscoveryOptions
	Limits           Limits
	RowsAffectedMode RowsAffectedMode
	ResetMode        ResetMode
	PrepareMode      PrepareMode
	// EmulateUnsupportedPstmts retries an unsupported standalone server PREPARE
	// through the existing client-preparation path before business execution.
	EmulateUnsupportedPstmts bool
	AllowMultiStatements     bool
	// Interactive requests the server's interactive session timeout; default false.
	Interactive bool
	// ConnectionAttributes supplies application metadata, encoded using Session.Charset.
	// Keys starting with "_" and "ob_capability_flag" are reserved. Nil adds no
	// application attributes; protocol and proxy identity attributes are generated separately.
	ConnectionAttributes map[string]string
	// CreateDatabaseIfMissing creates and selects Database on new MySQL-mode connections.
	// It is opt-in, requires a nonempty Database, and never applies to ChangeUser or CancelQuery.
	CreateDatabaseIfMissing bool
	// ReadTimeout bounds each underlying network read; zero disables it.
	// Earlier context deadlines still apply. A timeout makes the connection unusable.
	ReadTimeout time.Duration
}

// ConfigError identifies an invalid field without retaining its sensitive value.
//
//nolint:revive // Preserve the established public ConfigError name for source compatibility.
type ConfigError struct{ Field string }

func (e *ConfigError) Error() string { return "oceanbase: invalid configuration: " + e.Field }

// Normalize validates cfg, applies defaults and returns an independent configuration snapshot.
// It does not dial, discover endpoints or invoke authentication callbacks.
func Normalize(cfg Config) (Config, error) {
	if (cfg.User == "" && cfg.Credentials == nil) || strings.ContainsRune(cfg.User, 0) {
		return Config{}, &ConfigError{Field: "User"}
	}
	if strings.ContainsRune(cfg.Database, 0) {
		return Config{}, &ConfigError{Field: configDatabaseField}
	}
	if cfg.CompatibilityMode > CompatibilityModeOracle {
		return Config{}, &ConfigError{Field: "CompatibilityMode"}
	}
	if cfg.RowsAffectedMode > ChangedRows || (cfg.CompatibilityMode == CompatibilityModeOracle && cfg.RowsAffectedMode == ChangedRows) {
		return Config{}, &ConfigError{Field: "RowsAffectedMode"}
	}
	if cfg.ResetMode > ResetFull {
		return Config{}, &ConfigError{Field: "ResetMode"}
	}
	if cfg.PrepareMode > PrepareClient {
		return Config{}, &ConfigError{Field: "PrepareMode"}
	}
	if err := cfg.validateDriverOptions(); err != nil {
		return Config{}, err
	}
	if cfg.ConnectTimeout < 0 {
		return Config{}, &ConfigError{Field: "ConnectTimeout"}
	}
	if cfg.ReadTimeout < 0 {
		return Config{}, &ConfigError{Field: "ReadTimeout"}
	}
	if cfg.ConnectTimeout == 0 {
		cfg.ConnectTimeout = 10 * time.Second
	}
	var err error
	if err = cfg.normalizeTransport(); err != nil {
		return Config{}, err
	}
	if err = cfg.normalizeRouting(); err != nil {
		return Config{}, err
	}
	if cfg.Limits.MaxMessageBytes < 0 || cfg.Limits.MaxLOBBytes < 0 || cfg.Limits.FetchSize < 0 || cfg.Limits.MaxResultItems < 0 || cfg.Limits.CleanupTimeout < 0 || cfg.Limits.CommitTimeout < 0 {
		return Config{}, &ConfigError{Field: "Limits"}
	}
	if cfg.Limits.MaxMessageBytes == 0 {
		cfg.Limits.MaxMessageBytes = 64 << 20
	}
	if cfg.Limits.MaxLOBBytes == 0 {
		cfg.Limits.MaxLOBBytes = 16 << 20
	}
	if cfg.Limits.FetchSize == 0 {
		cfg.Limits.FetchSize = 128
	}
	if cfg.Limits.MaxResultItems == 0 {
		cfg.Limits.MaxResultItems = 1024
	}
	if cfg.Limits.CleanupTimeout == 0 {
		cfg.Limits.CleanupTimeout = time.Second
	}
	if cfg.Limits.CommitTimeout == 0 {
		cfg.Limits.CommitTimeout = 10 * time.Second
	}
	return cloneConfigOptions(cfg)
}

func (cfg *Config) validateDriverOptions() error {
	if err := cfg.Discovery.normalize(); err != nil {
		return err
	}
	if err := cfg.Diagnostics.validate(); err != nil {
		return err
	}
	cfg.Protocol.normalize()
	if err := validateProtocolOptions(cfg.Protocol); err != nil {
		return err
	}
	return cfg.Execution.normalize()
}

func normalizeAddress(addr string) (string, error) {
	value, err := configspec.NormalizeAddress(addr)
	if err != nil {
		return "", &ConfigError{Field: configAddrField}
	}
	return value, nil
}
