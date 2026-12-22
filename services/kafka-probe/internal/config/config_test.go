package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestFromEnvDefaults(t *testing.T) {
	cfg, err := FromEnv(env(map[string]string{"PROBE_BROKERS": "a:9092, b:9092,"}))
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		Brokers:    []string{"a:9092", "b:9092"},
		Topic:      "kafka-probe",
		Group:      "kafka-probe",
		Interval:   time.Second,
		ListenAddr: ":8080",
	}
	if !reflect.DeepEqual(cfg, want) {
		t.Fatalf("got %+v, want %+v", cfg, want)
	}
}

func TestFromEnvErrors(t *testing.T) {
	tests := map[string]struct {
		vars map[string]string
		want string
	}{
		"no brokers":       {map[string]string{}, "PROBE_BROKERS is required"},
		"bad interval":     {map[string]string{"PROBE_BROKERS": "a:1", "PROBE_INTERVAL": "soon"}, "PROBE_INTERVAL"},
		"too fast":         {map[string]string{"PROBE_BROKERS": "a:1", "PROBE_INTERVAL": "1ms"}, "below the 10ms minimum"},
		"tls without CA":   {map[string]string{"PROBE_BROKERS": "a:1", "PROBE_TLS_CERT_FILE": "c", "PROBE_TLS_KEY_FILE": "k"}, "PROBE_TLS_CA_FILE is required"},
		"cert without key": {map[string]string{"PROBE_BROKERS": "a:1", "PROBE_TLS_CA_FILE": "ca", "PROBE_TLS_CERT_FILE": "c"}, "must be set together"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := FromEnv(env(tt.vars))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got error %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestTLSLoad(t *testing.T) {
	dir := t.TempDir()
	certPEM, keyPEM := selfSigned(t)
	write := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	ca := write("ca.crt", certPEM)
	crt := write("user.crt", certPEM)
	key := write("user.key", keyPEM)

	cfg, err := FromEnv(env(map[string]string{
		"PROBE_BROKERS": "a:9093", "PROBE_TLS_CA_FILE": ca,
		"PROBE_TLS_CERT_FILE": crt, "PROBE_TLS_KEY_FILE": key,
	}))
	if err != nil {
		t.Fatal(err)
	}
	tlsCfg, err := cfg.TLS.Load()
	if err != nil {
		t.Fatal(err)
	}
	if tlsCfg.InsecureSkipVerify || tlsCfg.RootCAs == nil || len(tlsCfg.Certificates) != 1 {
		t.Fatalf("unexpected tls config: %+v", tlsCfg)
	}

	if _, err := (TLSFiles{CAFile: write("empty.crt", nil)}).Load(); err == nil {
		t.Fatal("Load with an empty CA file succeeded, want error")
	}
}

func selfSigned(t *testing.T) (certPEM, keyPEM []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "kafka-probe-test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IsCA:         true,
		KeyUsage:     x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
}
