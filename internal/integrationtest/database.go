// Package integrationtest shares database profiles and error assertions for integration tests.
package integrationtest

import (
	context "context"
	"crypto/tls"
	"crypto/x509"
	sql "database/sql"
	errors "errors"
	os "os"
	runtime "runtime"
	testing "testing"
	time "time"

	oceanbase "github.com/cocosip/go-oceanbase"
)

// Profile identifies an optional real database environment.
type Profile struct {
	Name, Env string
	Mode      oceanbase.CompatibilityMode
}

// SelectParameterSQL is the shared scalar parameter query.
const SelectParameterSQL = "SELECT ?"

// OracleDualSuffix selects an Oracle scalar expression from dual.
const OracleDualSuffix = " FROM dual"

// Profiles selects the requested direct or proxy test environments.
func Profiles(name string) ([]Profile, error) {
	all := []Profile{{"mysql", "OB_MYSQL_DSN", oceanbase.CompatibilityModeMySQL}, {"oracle", "OB_ORACLE_DSN", oceanbase.CompatibilityModeOracle}, {"proxy-mysql", "OBPROXY_MYSQL_DSN", oceanbase.CompatibilityModeMySQL}, {"proxy-oracle", "OBPROXY_ORACLE_DSN", oceanbase.CompatibilityModeOracle}}
	if name == "" || name == "all" {
		return all, nil
	}
	for _, p := range all {
		if p.Name == name {
			return []Profile{p}, nil
		}
	}
	return nil, errors.New("invalid integration profile")
}

// ProfileConfig reads and validates one configured environment.
func ProfileConfig(t *testing.T, p Profile) oceanbase.Config {
	t.Helper()
	dsn := os.Getenv(p.Env)
	if dsn == "" {
		if os.Getenv("OB_TEST_REQUIRE") == "1" {
			t.Fatal("required profile missing: " + p.Name)
		}
		t.Skip("profile not configured: " + p.Name)
	}
	cfg, err := oceanbase.ParseDSN(dsn)
	if err != nil {
		t.Fatal("invalid DSN for profile: " + p.Name)
	}
	if cfg.CompatibilityMode != oceanbase.CompatibilityModeAuto && cfg.CompatibilityMode != p.Mode {
		t.Fatal("DSN mode differs from profile: " + p.Name)
	}
	cfg.CompatibilityMode = p.Mode
	if err := applyTLSFromEnv(&cfg); err != nil {
		t.Fatal("invalid TLS fixture configuration for profile: " + p.Name)
	}
	return cfg
}

// applyTLSFromEnv enables TLS for every integration profile when TLS fixture
// environment variables are present. ServerName is mandatory; an empty CA file
// uses the system roots, and the client certificate pair enables mutual TLS.
func applyTLSFromEnv(cfg *oceanbase.Config) error {
	caFile := os.Getenv("OB_TEST_TLS_CA")
	serverName := os.Getenv("OB_TEST_TLS_SERVER_NAME")
	clientCert := os.Getenv("OB_TEST_TLS_CLIENT_CERT")
	clientKey := os.Getenv("OB_TEST_TLS_CLIENT_KEY")
	if caFile == "" && serverName == "" && clientCert == "" && clientKey == "" {
		return nil
	}
	if serverName == "" {
		return errors.New("OB_TEST_TLS_SERVER_NAME is required for TLS profiles")
	}
	if (clientCert == "") != (clientKey == "") {
		return errors.New("OB_TEST_TLS_CLIENT_CERT and OB_TEST_TLS_CLIENT_KEY must be set together")
	}
	tlsConfig := &tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12}
	if caFile != "" {
		pem, err := os.ReadFile(caFile)
		if err != nil {
			return errors.New("cannot read OB_TEST_TLS_CA")
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(pem) {
			return errors.New("OB_TEST_TLS_CA contains no certificates")
		}
		tlsConfig.RootCAs = roots
	}
	if clientCert != "" {
		certificate, err := tls.LoadX509KeyPair(clientCert, clientKey)
		if err != nil {
			return errors.New("cannot load the OB_TEST_TLS_CLIENT_CERT/OB_TEST_TLS_CLIENT_KEY pair")
		}
		tlsConfig.Certificates = []tls.Certificate{certificate}
	}
	cfg.TLSConfig = tlsConfig
	return nil
}

// OpenProfile opens a bounded pool and registers cleanup.
func OpenProfile(t *testing.T, p Profile) *sql.DB {
	t.Helper()
	cfg := ProfileConfig(t, p)
	connector, err := oceanbase.NewConnector(cfg)
	if err != nil {
		t.Fatal("invalid config for profile: " + p.Name)
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error("close failed for profile: " + p.Name)
		}
	})
	t.Logf("profile=%s mode_constraint=%d go=%s os=%s arch=%s", p.Name, p.Mode, runtime.Version(), runtime.GOOS, runtime.GOARCH)
	return db
}

// TestContext creates the standard integration operation deadline.
func TestContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// FailOperation reports the server code without exposing SQL or credentials.
func FailOperation(t *testing.T, operation string, err error) {
	t.Helper()
	var server *oceanbase.Error
	if errors.As(err, &server) {
		t.Fatalf("%s failed: server code=%d SQLSTATE=%s", operation, server.Code, server.SQLState)
	}
	t.Fatalf("%s failed: %T: %v", operation, err, err)
}

// DuplicateKey accepts only the mode-specific duplicate server error.
func DuplicateKey(err error, mode oceanbase.CompatibilityMode) bool {
	code := uint32(1062)
	if mode == oceanbase.CompatibilityModeOracle {
		code = 1
	}
	return OnlyServerErrorCode(err, code)
}

// OnlyServerErrorCode requires every joined cause to be the expected server code.
func OnlyServerErrorCode(err error, code uint32, allowed ...error) bool {
	for _, sentinel := range allowed {
		if err == sentinel {
			return true
		}
	}
	if group, ok := err.(interface{ Unwrap() []error }); ok {
		causes := group.Unwrap()
		if len(causes) == 0 {
			return false
		}
		for _, cause := range causes {
			if !OnlyServerErrorCode(cause, code, allowed...) {
				return false
			}
		}
		return true
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		return OnlyServerErrorCode(wrapped.Unwrap(), code, allowed...)
	}
	server, ok := err.(*oceanbase.Error)
	return ok && server != nil && server.Code == code
}

// XAFlagRejected identifies the established MySQL flag rejection response.
func XAFlagRejected(err error, mode oceanbase.CompatibilityMode) bool {
	var server *oceanbase.Error
	return mode == oceanbase.CompatibilityModeMySQL && errors.As(err, &server) && server != nil && OnlyServerErrorCode(err, 1398, oceanbase.ErrXA)
}
