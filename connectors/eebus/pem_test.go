package main

import (
	"context"
	"crypto/tls"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestPEMMemoryCredentials(t *testing.T) {
	cfg := testConfig(t)
	certBytes, err := os.ReadFile(value(cfg, "certificate_file"))
	if err != nil {
		t.Fatal(err)
	}
	keyBytes, err := os.ReadFile(value(cfg, "key_file"))
	if err != nil {
		t.Fatal(err)
	}
	cfg["certificate_pem"] = string(certBytes)
	cfg["private_key_pem"] = string(keyBytes)
	// Neither missing file may be accessed when a PEM pair is supplied.
	cfg["certificate_file"] = "/unavailable/cert.pem"
	cfg["key_file"] = "/unavailable/key.pem"
	c, err := parseDriverConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(c.identity(), string(keyBytes)) {
		t.Fatal("cache identity contains raw private key")
	}
	oldOpen := openEndpoint
	defer func() { openEndpoint = oldOpen }()
	sentinel := errors.New("transport reached with parsed in-memory certificate")
	openEndpoint = func(_ eebusConfig, pair tls.Certificate) (endpoint, error) {
		if len(pair.Certificate) == 0 || pair.PrivateKey == nil {
			t.Fatal("PEM pair not loaded")
		}
		return nil, sentinel
	}
	if _, err = (&endpointManager{}).get(context.Background(), c); !errors.Is(err, sentinel) {
		t.Fatal("in-memory credentials failed before transport")
	}
	for _, key := range []string{"certificate_pem", "private_key_pem"} {
		broken := clone(cfg)
		delete(broken, key)
		if _, err = parseDriverConfig(broken); err == nil {
			t.Fatal("accepted incomplete PEM pair")
		}
	}
	broken := clone(cfg)
	broken["private_key_pem"] = "malformed-secret-marker"
	bad, _ := parseDriverConfig(broken)
	_, err = (&endpointManager{}).get(context.Background(), bad)
	if err == nil || strings.Contains(err.Error(), "malformed-secret-marker") {
		t.Fatal("invalid PEM was accepted or disclosed")
	}
	other := testConfig(t)
	otherKey, err := os.ReadFile(value(other, "key_file"))
	if err != nil {
		t.Fatal(err)
	}
	broken["private_key_pem"] = string(otherKey)
	bad, _ = parseDriverConfig(broken)
	if _, err = (&endpointManager{}).get(context.Background(), bad); err == nil {
		t.Fatal("accepted mismatched certificate and key")
	}
	for _, address := range []string{"sim-eebus", "host:0", "host:65536", ":4716"} {
		broken := clone(cfg)
		broken["peer_address"] = address
		if _, err = parseDriverConfig(broken); err == nil {
			t.Fatal("accepted invalid peer address")
		}
	}
}
