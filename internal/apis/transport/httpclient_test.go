package transport

import (
	"crypto/tls"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// a self-signed CA PEM is not needed: AppendCertsFromPEM only needs to parse a
// certificate block. We reuse Go's test cert via a minimal valid PEM check by
// asserting behavior on malformed vs well-formed input.

func TestTLSConfigInsecure(t *testing.T) {
	cfg, err := TLSConfig("", true)
	require.NoError(t, err)
	assert.True(t, cfg.InsecureSkipVerify)
	assert.Equal(t, uint16(tls.VersionTLS12), cfg.MinVersion)
}

func TestTLSConfigNoCANoInsecure(t *testing.T) {
	cfg, err := TLSConfig("", false)
	require.NoError(t, err)
	assert.False(t, cfg.InsecureSkipVerify)
	assert.Nil(t, cfg.RootCAs)
}

func TestTLSConfigRejectsBadCA(t *testing.T) {
	_, err := TLSConfig("not a certificate", false)
	require.Error(t, err)
}

func TestTLSConfigReadsCAFromPath(t *testing.T) {
	_, err := TLSConfig(filepath.Join(t.TempDir(), "missing.pem"), false)
	require.Error(t, err, "a non-existent path that is not inline PEM should error")
}

func TestTLSConfigAcceptsInlinePEM(t *testing.T) {
	cfg, err := TLSConfig(testCAPEM, false)
	require.NoError(t, err)
	require.NotNil(t, cfg.RootCAs)
}

func TestNewHTTPClientHasTimeout(t *testing.T) {
	c, err := NewHTTPClient("", true)
	require.NoError(t, err)
	assert.Positive(t, c.Timeout)
}

func TestMain(m *testing.M) {
	os.Exit(m.Run())
}

// testCAPEM is a valid self-signed CA certificate used only to exercise the PEM
// parsing path (not for any real TLS handshake).
const testCAPEM = `-----BEGIN CERTIFICATE-----
MIIBhTCCASugAwIBAgIQIRi6zePL6mKjOipn+dNuaTAKBggqhkjOPQQDAjASMRAw
DgYDVQQKEwdBY21lIENvMB4XDTE3MTAyMDE5NDMwNloXDTE4MTAyMDE5NDMwNlow
EjEQMA4GA1UEChMHQWNtZSBDbzBZMBMGByqGSM49AgEGCCqGSM49AwEHA0IABD0d
7VNhbWvZLWPuj/RtHFjvtJBEwOkhbN/BnnE8rnZR8+sbwnc/KhCk3FhnpHZnQz7B
5aETbbIgmuvewdjvSBSjYzBhMA4GA1UdDwEB/wQEAwICpDATBgNVHSUEDDAKBggr
BgEFBQcDATAPBgNVHRMBAf8EBTADAQH/MCkGA1UdEQQiMCCCDmxvY2FsaG9zdDo1
NDUzgg4xMjcuMC4wLjE6NTQ1MzAKBggqhkjOPQQDAgNIADBFAiEA2zpJEPQyz6/l
Wf86aX6PepsntZv2GYlA5UpabfT2EZICICpJ5h/iI+i341gBmLiAFQOyTDT+/wQc
6MF9+Yw1Yy0t
-----END CERTIFICATE-----`
