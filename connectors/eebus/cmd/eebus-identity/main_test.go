package main

import (
	"crypto/tls"
	"crypto/x509"
	"os"
	"path/filepath"
	"testing"

	"github.com/enbility/ship-go/cert"
)

func TestPersistentIdentity(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "identity")
	if err := run(dir); err != nil {
		t.Fatal(err)
	}
	cp, kp := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	certificate, err := tls.LoadX509KeyPair(cp, kp)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(certificate.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	ski, err := cert.SkiFromCertificate(leaf)
	if err != nil || len(ski) != 40 {
		t.Fatal("invalid SHIP identity", err)
	}
	before, _ := os.ReadFile(kp)
	if err = run(dir); err == nil {
		t.Fatal("overwrote existing identity")
	}
	after, _ := os.ReadFile(kp)
	if string(before) != string(after) {
		t.Fatal("existing identity changed")
	}
	info, err := os.Stat(kp)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("private key permissions", err)
	}
}
