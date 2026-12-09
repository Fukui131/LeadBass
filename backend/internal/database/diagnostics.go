package database

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

var sqlStatePattern = regexp.MustCompile(`^[A-Z0-9]{5}$`)

// Diagnose returns a safe description without retaining the original driver error.
func Diagnose(err error) error {
	var parseError *pgconn.ParseConfigError
	if errors.As(err, &parseError) {
		// pgx exposes the CA failure as the parse error's unwrapped cause.
		// Only use its text to match known errors. It can contain a file path.
		if cause := parseError.Unwrap(); cause != nil {
			switch {
			case strings.HasPrefix(cause.Error(), "unable to read CA file:"):
				return errors.New("could not read the SSL CA certificate file. Check sslrootcert and the container mount")
			case cause.Error() == "unable to add CA to cert pool":
				return errors.New("SSL CA certificate file contains no valid PEM certificate")
			}
		}
		return errors.New("could not parse PostgreSQL connection settings")
	}

	var serverError *pgconn.PgError
	if errors.As(err, &serverError) {
		return diagnoseServerError(serverError)
	}

	var dnsError *net.DNSError
	if errors.As(err, &dnsError) {
		if dnsError.Timeout() {
			return errors.New("PostgreSQL DNS lookup timed out")
		}
		return errors.New("PostgreSQL DNS lookup failed. Check the Session Pooler host and container DNS")
	}
	if errors.Is(err, context.DeadlineExceeded) || pgconn.Timeout(err) {
		return errors.New("PostgreSQL operation timed out. Check network reachability and connect_timeout")
	}

	var hostnameError x509.HostnameError
	if errors.As(err, &hostnameError) {
		return errors.New("TLS hostname verification failed. Check the exact Session Pooler host in Connect")
	}
	var certificateError *tls.CertificateVerificationError
	var unknownAuthority x509.UnknownAuthorityError
	var invalidCertificate x509.CertificateInvalidError
	if errors.As(err, &certificateError) || errors.As(err, &unknownAuthority) || errors.As(err, &invalidCertificate) {
		return errors.New("TLS certificate verification failed. Check the Supabase CA certificate")
	}

	var networkError *net.OpError
	if errors.As(err, &networkError) {
		if networkError.Timeout() {
			return errors.New("PostgreSQL network operation timed out")
		}
		if networkError.Op == "dial" {
			return errors.New("PostgreSQL TCP connection failed. Check access to the configured host and port")
		}
		return errors.New("PostgreSQL transport failed after connecting")
	}
	return errors.New("PostgreSQL driver returned an unexpected error")
}

func diagnoseServerError(err *pgconn.PgError) error {
	message := strings.ToLower(err.Message)
	var diagnosis string
	switch {
	case err.Code == "28P01" || strings.Contains(message, "password authentication failed"):
		diagnosis = "database password authentication failed. Verify the existing password and its URI encoding"
	case strings.Contains(message, "tenant or user not found"),
		strings.Contains(message, "tenant/user") && strings.Contains(message, "not found"),
		strings.HasPrefix(message, "role ") && strings.HasSuffix(message, " does not exist"):
		diagnosis = "Session Pooler could not match the project or database username. Check both against Connect"
	case err.Code == "28000":
		diagnosis = "PostgreSQL rejected the configured login. Check the database role and access settings"
	default:
		diagnosis = "PostgreSQL server returned an error"
	}
	if sqlStatePattern.MatchString(err.Code) {
		return fmt.Errorf("%s (SQLSTATE %s)", diagnosis, err.Code)
	}
	return errors.New(diagnosis)
}
