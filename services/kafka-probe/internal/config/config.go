// Package config loads the probe's settings from the environment.
package config

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// Config is the validated probe configuration.
type Config struct {
	Brokers    []string
	Topic      string
	Group      string
	Interval   time.Duration
	ListenAddr string
	// TLS is nil for a plaintext listener.
	TLS *TLSFiles
}

// TLSFiles point at PEM files, e.g. a mounted Strimzi KafkaUser secret.
// CertFile and KeyFile are optional together (server-authenticated TLS only).
type TLSFiles struct {
	CAFile   string
	CertFile string
	KeyFile  string
}

// FromEnv reads PROBE_* variables via getenv (os.Getenv in production).
func FromEnv(getenv func(string) string) (Config, error) {
	get := func(key, def string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return def
	}

	cfg := Config{
		Topic:      get("PROBE_TOPIC", "kafka-probe"),
		Group:      get("PROBE_GROUP", "kafka-probe"),
		ListenAddr: get("PROBE_LISTEN_ADDR", ":8080"),
	}
	var errs []error

	for _, b := range strings.Split(get("PROBE_BROKERS", ""), ",") {
		if b = strings.TrimSpace(b); b != "" {
			cfg.Brokers = append(cfg.Brokers, b)
		}
	}
	if len(cfg.Brokers) == 0 {
		errs = append(errs, errors.New("PROBE_BROKERS is required (comma-separated host:port)"))
	}

	interval, err := time.ParseDuration(get("PROBE_INTERVAL", "1s"))
	switch {
	case err != nil:
		errs = append(errs, fmt.Errorf("PROBE_INTERVAL: %w", err))
	case interval < 10*time.Millisecond:
		errs = append(errs, fmt.Errorf("PROBE_INTERVAL %s is below the 10ms minimum", interval))
	}
	cfg.Interval = interval

	files := TLSFiles{
		CAFile:   get("PROBE_TLS_CA_FILE", ""),
		CertFile: get("PROBE_TLS_CERT_FILE", ""),
		KeyFile:  get("PROBE_TLS_KEY_FILE", ""),
	}
	if files != (TLSFiles{}) {
		if files.CAFile == "" {
			errs = append(errs, errors.New("PROBE_TLS_CA_FILE is required when TLS is configured"))
		}
		if (files.CertFile == "") != (files.KeyFile == "") {
			errs = append(errs, errors.New("PROBE_TLS_CERT_FILE and PROBE_TLS_KEY_FILE must be set together"))
		}
		cfg.TLS = &files
	}

	if err := errors.Join(errs...); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Load reads the PEM files into a tls.Config. Certificate verification is
// always on: the CA is the cluster CA, never skipped.
func (f TLSFiles) Load() (*tls.Config, error) {
	caPEM, err := os.ReadFile(f.CAFile)
	if err != nil {
		return nil, fmt.Errorf("read CA: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, fmt.Errorf("no certificates found in %s", f.CAFile)
	}
	cfg := &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	if f.CertFile != "" {
		cert, err := tls.LoadX509KeyPair(f.CertFile, f.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("load client certificate: %w", err)
		}
		cfg.Certificates = []tls.Certificate{cert}
	}
	return cfg, nil
}
