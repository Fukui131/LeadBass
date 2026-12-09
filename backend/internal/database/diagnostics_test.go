package database

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestDiagnose(t *testing.T) {
	const secret = "hidden-fixture"
	for _, tt := range []struct {
		name string
		err  error
		want string
	}{
		{"password", &pgconn.PgError{Code: "28P01", Message: secret}, "password authentication failed"},
		{"pooler password", &pgconn.PgError{Code: "XX000", Message: "password authentication failed for " + secret}, "password authentication failed"},
		{"pooler user", &pgconn.PgError{Code: "XX000", Message: "(ENOTFOUND) tenant/user " + secret + " not found"}, "could not match the project or database username"},
		{"server", &pgconn.PgError{Code: "53300", Message: secret, Detail: secret}, "server returned an error (SQLSTATE 53300)"},
		{"invalid server code", &pgconn.PgError{Code: secret, Message: secret}, "server returned an error"},
		{"parse", pgconn.NewParseConfigError(secret, "fixture parse error", errors.New(secret)), "could not parse"},
		{"dns", &net.DNSError{Name: secret, IsNotFound: true}, "DNS lookup failed"},
		{"dns timeout", &net.DNSError{Name: secret, IsTimeout: true}, "DNS lookup timed out"},
		{"tcp refused", &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}, "TCP connection failed"},
		{"timeout", context.DeadlineExceeded, "operation timed out"},
		{"hostname", &tls.CertificateVerificationError{Err: x509.HostnameError{Certificate: &x509.Certificate{}, Host: secret}}, "TLS hostname verification failed"},
		{"certificate", &tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}}, "TLS certificate verification failed"},
		{"unknown", errors.New(secret), "unexpected error"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			wrapped := fmt.Errorf("%s: %w", secret, tt.err)
			got := Diagnose(wrapped)
			if !strings.Contains(got.Error(), tt.want) || strings.Contains(got.Error(), secret) || errors.Unwrap(got) != nil {
				t.Fatalf("expected a safe diagnosis containing %q", tt.want)
			}
		})
	}
}

func TestOpenDiagnosesInvalidCA(t *testing.T) {
	dir := t.TempDir()
	invalid := filepath.Join(dir, "private-invalid.pem")
	if err := os.WriteFile(invalid, []byte("not a certificate"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		cert string
		want string
	}{
		{filepath.Join(dir, "private-missing.pem"), "could not read the SSL CA certificate file"},
		{invalid, "contains no valid PEM certificate"},
	} {
		dsn := "postgresql://app:private-password@db.example:5432/db?sslmode=verify-full&sslrootcert=" + tt.cert
		_, err := Open(dsn, true)
		if err == nil || !strings.Contains(err.Error(), tt.want) || strings.Contains(err.Error(), "private-") {
			t.Fatalf("expected a safe CA diagnosis containing %q", tt.want)
		}
	}
}
