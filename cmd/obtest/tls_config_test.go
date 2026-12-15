package main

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
	"strings"
	"testing"
	"time"
)

const testTargetDSN = "oceanbase://root%40obmysql:secret@127.0.0.1:2881/appdb?compatibilityMode=mysql"

const testServerName = "127.0.0.1"

func writeTestCertificate(t *testing.T, dir, prefix string) (certFile, keyFile string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "obtest"},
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

func TestTargetTLSConfig(t *testing.T) {
	dir := t.TempDir()
	caFile, keyFile := writeTestCertificate(t, dir, "client")
	_, otherKey := writeTestCertificate(t, dir, "other")
	invalidCA := filepath.Join(dir, "invalid.pem")
	if err := os.WriteFile(invalidCA, []byte("not a certificate"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := (targetConfig{DSN: testTargetDSN}).driverConfig()
	if err != nil || cfg.TLSConfig != nil {
		t.Fatalf("target without tls: cfg=%v err=%v", cfg.TLSConfig, err)
	}

	cfg, err = (targetConfig{DSN: testTargetDSN, TLS: &tlsTargetConfig{CAFile: caFile, ServerName: testServerName}}).driverConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TLSConfig == nil || cfg.TLSConfig.ServerName != testServerName || cfg.TLSConfig.MinVersion != tls.VersionTLS12 || cfg.TLSConfig.RootCAs == nil || len(cfg.TLSConfig.Certificates) != 0 {
		t.Fatalf("unexpected TLS config: %+v", cfg.TLSConfig)
	}

	cfg, err = (targetConfig{DSN: testTargetDSN, TLS: &tlsTargetConfig{ServerName: testServerName, ClientCertFile: caFile, ClientKeyFile: keyFile}}).driverConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TLSConfig == nil || cfg.TLSConfig.RootCAs != nil || len(cfg.TLSConfig.Certificates) != 1 {
		t.Fatalf("unexpected mTLS config: %+v", cfg.TLSConfig)
	}

	for name, tc := range map[string]tlsTargetConfig{
		"missing-server-name": {CAFile: caFile},
		"missing-ca-file":     {ServerName: testServerName, CAFile: filepath.Join(dir, "missing.pem")},
		"invalid-ca-file":     {ServerName: testServerName, CAFile: invalidCA},
		"cert-without-key":    {ServerName: testServerName, ClientCertFile: caFile},
		"key-without-cert":    {ServerName: testServerName, ClientKeyFile: keyFile},
		"mismatched-pair":     {ServerName: testServerName, ClientCertFile: caFile, ClientKeyFile: otherKey},
	} {
		t.Run(name, func(t *testing.T) {
			tlsCfg := tc
			_, err := (targetConfig{DSN: testTargetDSN, TLS: &tlsCfg}).driverConfig()
			if err == nil {
				t.Fatal("invalid TLS target accepted")
			}
			if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), dir) {
				t.Fatalf("TLS configuration error exposed sensitive input: %v", err)
			}
		})
	}
}

func TestConfigAcceptsTLSObject(t *testing.T) {
	input := `{"targets":[{"name":"tls","dsn":"` + testTargetDSN + `","tls":{"ca_file":"ca.pem","server_name":"` + testServerName + `","client_cert_file":"client.pem","client_key_file":"client.key"}}]}`
	cfg, err := readConfig(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Targets) != 1 || cfg.Targets[0].TLS == nil || cfg.Targets[0].TLS.ServerName != testServerName || cfg.Targets[0].TLS.CAFile != "ca.pem" {
		t.Fatalf("TLS target not decoded: %+v", cfg.Targets)
	}
	unknown := `{"targets":[{"name":"tls","dsn":"` + testTargetDSN + `","tls":{"server_name":"` + testServerName + `","typo":"x"}}]}`
	if _, err := readConfig(strings.NewReader(unknown)); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("unknown tls field accepted or exposed: %v", err)
	}
}
