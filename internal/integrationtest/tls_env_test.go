package integrationtest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	oceanbase "github.com/cocosip/go-oceanbase"
)

func writeTLSTestCertificate(t *testing.T, dir, prefix string) (certFile, keyFile string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "integrationtest"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certFile = filepath.Join(dir, prefix+".pem")
	keyFile = filepath.Join(dir, prefix+".key")
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		t.Fatal(err)
	}
	return certFile, keyFile
}

func TestApplyTLSFromEnv(t *testing.T) {
	for _, name := range []string{"OB_TEST_TLS_CA", "OB_TEST_TLS_SERVER_NAME", "OB_TEST_TLS_CLIENT_CERT", "OB_TEST_TLS_CLIENT_KEY"} {
		t.Setenv(name, "")
	}
	cfg := oceanbase.Config{}
	if err := applyTLSFromEnv(&cfg); err != nil || cfg.TLSConfig != nil {
		t.Fatalf("empty TLS environment changed config: err=%v tls=%v", err, cfg.TLSConfig)
	}

	dir := t.TempDir()
	certFile, keyFile := writeTLSTestCertificate(t, dir, "client")
	_, otherKey := writeTLSTestCertificate(t, dir, "other")
	invalidCA := filepath.Join(dir, "invalid.pem")
	if err := os.WriteFile(invalidCA, []byte("not a certificate"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("OB_TEST_TLS_CA", certFile)
	if err := applyTLSFromEnv(&cfg); err == nil {
		t.Fatal("TLS without server name accepted")
	}
	t.Setenv("OB_TEST_TLS_SERVER_NAME", "172.16.2.101")
	if err := applyTLSFromEnv(&cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.TLSConfig == nil || cfg.TLSConfig.ServerName != "172.16.2.101" || cfg.TLSConfig.MinVersion != tls.VersionTLS12 || cfg.TLSConfig.RootCAs == nil || len(cfg.TLSConfig.Certificates) != 0 {
		t.Fatalf("unexpected TLS config: %+v", cfg.TLSConfig)
	}

	cfg = oceanbase.Config{}
	t.Setenv("OB_TEST_TLS_CLIENT_CERT", certFile)
	if err := applyTLSFromEnv(&cfg); err == nil {
		t.Fatal("client certificate without key accepted")
	}
	t.Setenv("OB_TEST_TLS_CLIENT_KEY", keyFile)
	if err := applyTLSFromEnv(&cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.TLSConfig == nil || len(cfg.TLSConfig.Certificates) != 1 {
		t.Fatalf("client certificate not loaded: %+v", cfg.TLSConfig)
	}

	for name, setup := range map[string]func(){
		"missing-ca-file": func() { t.Setenv("OB_TEST_TLS_CA", filepath.Join(dir, "missing.pem")) },
		"invalid-ca-file": func() { t.Setenv("OB_TEST_TLS_CA", invalidCA) },
		"mismatched-key":  func() { t.Setenv("OB_TEST_TLS_CA", certFile); t.Setenv("OB_TEST_TLS_CLIENT_KEY", otherKey) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("OB_TEST_TLS_CA", certFile)
			t.Setenv("OB_TEST_TLS_CLIENT_KEY", keyFile)
			t.Setenv("OB_TEST_TLS_SERVER_NAME", "172.16.2.101")
			t.Setenv("OB_TEST_TLS_CLIENT_CERT", certFile)
			setup()
			cfg := oceanbase.Config{}
			if err := applyTLSFromEnv(&cfg); err == nil {
				t.Fatal("invalid TLS environment accepted")
			}
		})
	}
}
