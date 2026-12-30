package configspec

import (
	"crypto/tls"
	"crypto/x509"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestProtocolAttributes(t *testing.T) {
	base := ProtocolAttributes(false, false, false, false, false)
	if base["__mysql_client_type"] != "__ob_jdbc_client" || base["__ob_client_attribute_capability_flag"] != "5" || base["__proxy_capability_flag"] != "1048576" {
		t.Fatalf("unexpected base protocol attributes: %#v", base)
	}
	metadata := ProtocolAttributes(true, false, false, false, false)
	if metadata["__ob_client_attribute_capability_flag"] != "7" {
		t.Fatalf("metadata capability not declared: %#v", metadata)
	}
	proxy := ProtocolAttributes(false, true, true, false, true)
	got, ok := parseUint(proxy["__proxy_capability_flag"])
	if !ok {
		t.Fatalf("invalid proxy capability flag: %q", proxy["__proxy_capability_flag"])
	}
	want := uint64(1<<20 | 1<<3 | 1<<6 | 1<<8 | 1<<15 | 1<<14 | 1<<18)
	if got != want {
		t.Fatalf("proxy flags=%d want %d", got, want)
	}
	compressed := ProtocolAttributes(false, false, true, true, false)
	if compressed["__proxy_capability_flag"] != "1048576" {
		t.Fatalf("compression-required conflict left OB20 bits set: %#v", compressed)
	}
}

func parseUint(text string) (uint64, bool) {
	var value uint64
	if text == "" {
		return 0, false
	}
	for _, c := range text {
		if c < '0' || c > '9' {
			return 0, false
		}
		value = value*10 + uint64(c-'0')
	}
	return value, true
}

func TestCloneTLSConfigDeepCopiesContainers(t *testing.T) {
	legacyCert := tls.Certificate{
		Certificate:                  [][]byte{{1, 2}},
		OCSPStaple:                   []byte{3},
		SignedCertificateTimestamps:  [][]byte{{4}},
		SupportedSignatureAlgorithms: []tls.SignatureScheme{5},
	}
	source := &tls.Config{
		RootCAs:          x509.NewCertPool(),
		ClientCAs:        x509.NewCertPool(),
		NextProtos:       []string{"h2"},
		CipherSuites:     []uint16{0x1301},
		CurvePreferences: []tls.CurveID{tls.X25519},
		Certificates:     []tls.Certificate{legacyCert},
	}
	clone := CloneTLSConfig(source)
	if clone == source || clone.RootCAs == source.RootCAs || clone.ClientCAs == source.ClientCAs {
		t.Fatal("TLS config or cert pools were not cloned")
	}
	if !reflect.DeepEqual(clone.Certificates, source.Certificates) {
		t.Fatal("TLS certificate containers changed during clone")
	}
	clone.NextProtos[0] = "h1"
	clone.CipherSuites[0] = 0
	clone.CurvePreferences[0] = tls.CurveP256
	clone.Certificates[0].Certificate[0][0] = 9
	clone.Certificates[0].OCSPStaple[0] = 9
	clone.Certificates[0].SignedCertificateTimestamps[0][0] = 9
	clone.Certificates[0].SupportedSignatureAlgorithms[0] = 9
	if source.NextProtos[0] != "h2" || source.CipherSuites[0] != 0x1301 || source.CurvePreferences[0] != tls.X25519 ||
		source.Certificates[0].Certificate[0][0] != 1 || source.Certificates[0].OCSPStaple[0] != 3 ||
		source.Certificates[0].SignedCertificateTimestamps[0][0] != 4 || source.Certificates[0].SupportedSignatureAlgorithms[0] != 5 {
		t.Fatal("mutating the clone changed the source TLS configuration")
	}
	source.Certificates[0].Certificate[0][0] = 7
	if clone.Certificates[0].Certificate[0][0] != 9 {
		t.Fatal("mutating the source changed the cloned TLS certificate")
	}
}

func TestConnectionAddressValidation(t *testing.T) {
	for _, valid := range []string{"MYSQL", `Local\MYSQL`, `Global\MYSQL`, strings.Repeat("a", 220)} {
		if !ValidSharedMemoryName(valid) {
			t.Errorf("valid shared-memory name rejected: len=%d", len(valid))
		}
	}
	for _, invalid := range []string{"", `Local\`, `Local\a\b`, " MYSQL", "MYSQL ", strings.Repeat("a", 221), string([]byte{0xff}), "A\x00B"} {
		if ValidSharedMemoryName(invalid) {
			t.Errorf("invalid shared-memory name accepted: %q", invalid)
		}
	}
	for _, valid := range []string{`\\.\pipe\mysql`, `\\server\PIPE\name\sub`, `\\.\pipe\a-b`} {
		if !ValidPipeAddress(valid) {
			t.Errorf("valid pipe address rejected: %q", valid)
		}
	}
	for _, invalid := range []string{"", `/tmp/mysql`, `\\.\notpipe\x`, `\\.\pipe\`, `\\\pipe\x`, `\\.\pipe\..\x`, `\\.\pipe\a/../b`, "\\\\.\\pipe\\a\x00b", string([]byte{0xff})} {
		if ValidPipeAddress(invalid) {
			t.Errorf("invalid pipe address accepted: %q", invalid)
		}
	}
}

func TestSessionTimeZoneAndIdentifiers(t *testing.T) {
	if zone, ok := SessionTimeZone(nil); !ok || zone != "+00:00" {
		t.Fatalf("nil location: %q %v", zone, ok)
	}
	if zone, ok := SessionTimeZone(time.FixedZone("Pos", 5*3600+30*60)); !ok || zone != "+05:30" {
		t.Fatalf("positive offset: %q %v", zone, ok)
	}
	if zone, ok := SessionTimeZone(time.FixedZone("Neg", -5*3600)); !ok || zone != "-05:00" {
		t.Fatalf("negative offset: %q %v", zone, ok)
	}
	for _, loc := range []*time.Location{time.FixedZone("Seconds", 30), time.FixedZone("TooEast", 15*3600), time.FixedZone("TooWest", -13*3600)} {
		if _, ok := SessionTimeZone(loc); ok {
			t.Errorf("invalid offset accepted: %v", loc)
		}
	}
	for _, valid := range []string{"a", "_x", "wait_timeout", "A1_b2"} {
		if !SessionVariableName(valid) {
			t.Errorf("valid variable rejected: %q", valid)
		}
	}
	for _, invalid := range []string{"", "1x", "a-b", "a.b", "a b", "变量"} {
		if SessionVariableName(invalid) {
			t.Errorf("invalid variable accepted: %q", invalid)
		}
	}
	for _, valid := range []string{"America/New_York", "UTC+8", "Etc/GMT-1", "a.b"} {
		if !ZoneToken(valid, 32) {
			t.Errorf("valid zone token rejected: %q", valid)
		}
	}
	for _, invalid := range []string{"", "a b", "a:b", strings.Repeat("a", 33)} {
		if ZoneToken(invalid, 32) {
			t.Errorf("invalid zone token accepted: %q", invalid)
		}
	}
}
