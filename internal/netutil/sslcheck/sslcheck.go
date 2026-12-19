// Package sslcheck connects to a TLS server and reports its certificate
// chain, the negotiated protocol and whether the chain is trusted.
package sslcheck

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

// Cert describes one certificate of the chain.
type Cert struct {
	Subject      string    `json:"subject"`
	Issuer       string    `json:"issuer"`
	DNSNames     []string  `json:"dns_names"`
	IPAddresses  []string  `json:"ip_addresses,omitempty"`
	NotBefore    time.Time `json:"not_before"`
	NotAfter     time.Time `json:"not_after"`
	DaysLeft     int       `json:"days_left"`
	Serial       string    `json:"serial"`
	Key          string    `json:"key"`
	SignatureAlg string    `json:"signature_algorithm"`
	SHA256       string    `json:"sha256"`
	IsCA         bool      `json:"is_ca"`
}

// Result is the outcome of Check.
type Result struct {
	Address     string `json:"address"`
	ServerName  string `json:"server_name"`
	RemoteIP    string `json:"remote_ip"`
	Protocol    string `json:"protocol"`
	Cipher      string `json:"cipher"`
	ALPN        string `json:"alpn,omitempty"`
	Trusted     bool   `json:"trusted"`
	VerifyError string `json:"verify_error,omitempty"`
	Chain       []Cert `json:"chain"`
	// Expires and DaysLeft repeat the leaf certificate's values.
	Expires  time.Time `json:"expires"`
	DaysLeft int       `json:"days_left"`
}

// Options control Check.
type Options struct {
	Address    string         // host:port
	ServerName string         // SNI and the name verified; host of Address when empty
	Timeout    time.Duration  // for the connection and handshake
	Roots      *x509.CertPool // trusted roots; the system's when nil
	Now        time.Time      // verification time; time.Now when zero
}

// ConnectError is returned when no TLS session could be set up.
type ConnectError struct{ Err error }

func (e *ConnectError) Error() string { return e.Err.Error() }
func (e *ConnectError) Unwrap() error { return e.Err }

// Check connects to opts.Address and inspects the server's certificates. A
// certificate that fails verification is still reported, with Trusted set
// to false; only a failed connection or handshake is an error.
func Check(ctx context.Context, opts Options) (Result, error) {
	host, _, err := net.SplitHostPort(opts.Address)
	if err != nil {
		return Result{}, err
	}
	name := opts.ServerName
	if name == "" {
		name = host
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	d := tls.Dialer{Config: &tls.Config{
		ServerName:         name,
		InsecureSkipVerify: true, //nolint:gosec // the chain is verified below, so a bad one can still be described
		NextProtos:         []string{"h2", "http/1.1"},
	}}
	conn, err := d.DialContext(ctx, "tcp", opts.Address)
	if err != nil {
		return Result{}, &ConnectError{Err: describe(err)}
	}
	defer conn.Close()
	tc := conn.(*tls.Conn)
	cs := tc.ConnectionState()

	res := Result{
		Address:    opts.Address,
		ServerName: name,
		Protocol:   strings.TrimPrefix(tls.VersionName(cs.Version), "TLS "),
		Cipher:     tls.CipherSuiteName(cs.CipherSuite),
		ALPN:       cs.NegotiatedProtocol,
		Chain:      []Cert{},
	}
	if ra, ok := tc.RemoteAddr().(*net.TCPAddr); ok {
		res.RemoteIP = ra.IP.String()
	}
	for _, c := range cs.PeerCertificates {
		res.Chain = append(res.Chain, describeCert(c, now))
	}
	if len(cs.PeerCertificates) == 0 {
		res.VerifyError = "the server sent no certificate"
		return res, nil
	}
	leaf := cs.PeerCertificates[0]
	res.Expires, res.DaysLeft = leaf.NotAfter.UTC(), daysLeft(leaf.NotAfter, now)
	if err := Verify(cs.PeerCertificates, name, opts.Roots, now); err != nil {
		res.VerifyError = err.Error()
	} else {
		res.Trusted = true
	}
	return res, nil
}

// Verify checks that chain (leaf first) leads to a trusted root and that the
// leaf is valid for name at now.
func Verify(chain []*x509.Certificate, name string, roots *x509.CertPool, now time.Time) error {
	inter := x509.NewCertPool()
	for _, c := range chain[1:] {
		inter.AddCert(c)
	}
	_, err := chain[0].Verify(x509.VerifyOptions{DNSName: name, Roots: roots, Intermediates: inter, CurrentTime: now})
	if err == nil {
		return nil
	}
	var (
		inv x509.CertificateInvalidError
		hn  x509.HostnameError
		ua  x509.UnknownAuthorityError
	)
	switch {
	case errors.As(err, &inv) && inv.Reason == x509.Expired:
		if now.After(inv.Cert.NotAfter) {
			return fmt.Errorf("certificate expired on %s", inv.Cert.NotAfter.UTC().Format(time.DateOnly))
		}
		return fmt.Errorf("certificate is not valid before %s", inv.Cert.NotBefore.UTC().Format(time.DateOnly))
	case errors.As(err, &hn):
		return fmt.Errorf("certificate is not valid for %s", name)
	case errors.As(err, &ua):
		return errors.New("certificate is signed by an unknown authority (self-signed or missing intermediate)")
	}
	return err
}

func daysLeft(notAfter, now time.Time) int {
	return int(notAfter.Sub(now).Hours() / 24)
}

func describeCert(c *x509.Certificate, now time.Time) Cert {
	sum := sha256.Sum256(c.Raw)
	out := Cert{
		Subject:      name(c.Subject.CommonName, c.Subject.Organization, c.Subject.String()),
		Issuer:       name(c.Issuer.CommonName, c.Issuer.Organization, c.Issuer.String()),
		DNSNames:     c.DNSNames,
		NotBefore:    c.NotBefore.UTC(),
		NotAfter:     c.NotAfter.UTC(),
		DaysLeft:     daysLeft(c.NotAfter, now),
		Serial:       strings.ToUpper(c.SerialNumber.Text(16)),
		Key:          keyDescription(c),
		SignatureAlg: c.SignatureAlgorithm.String(),
		SHA256:       strings.ToUpper(hex.EncodeToString(sum[:])),
		IsCA:         c.IsCA,
	}
	if out.DNSNames == nil {
		out.DNSNames = []string{}
	}
	for _, ip := range c.IPAddresses {
		out.IPAddresses = append(out.IPAddresses, ip.String())
	}
	return out
}

func name(cn string, org []string, full string) string {
	switch {
	case cn != "":
		return cn
	case len(org) > 0:
		return org[0]
	}
	return full
}

func keyDescription(c *x509.Certificate) string {
	switch k := c.PublicKey.(type) {
	case *rsa.PublicKey:
		return fmt.Sprintf("RSA %d", k.N.BitLen())
	case *ecdsa.PublicKey:
		return "ECDSA " + k.Curve.Params().Name
	case ed25519.PublicKey:
		return "Ed25519"
	}
	return c.PublicKeyAlgorithm.String()
}

func describe(err error) error {
	var ne net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout() {
		return errors.New("timed out")
	}
	var oe *net.OpError
	if errors.As(err, &oe) && oe.Err != nil {
		return oe.Err
	}
	return err
}
