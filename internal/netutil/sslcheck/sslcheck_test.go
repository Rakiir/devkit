package sslcheck

import (
	"context"
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func server(t *testing.T) (*httptest.Server, *x509.CertPool) {
	t.Helper()
	s := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(s.Close)
	pool := x509.NewCertPool()
	pool.AddCert(s.Certificate())
	return s, pool
}

func TestCheckTrusted(t *testing.T) {
	s, pool := server(t)
	addr := strings.TrimPrefix(s.URL, "https://")
	res, err := Check(context.Background(), Options{Address: addr, ServerName: "example.com", Timeout: 5 * time.Second, Roots: pool})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Trusted || res.VerifyError != "" || res.Protocol == "" || res.Cipher == "" || len(res.Chain) == 0 || res.RemoteIP != "127.0.0.1" {
		t.Errorf("res = %+v", res)
	}
	leaf := res.Chain[0]
	if leaf.Key == "" || len(leaf.SHA256) != 64 || res.DaysLeft <= 0 {
		t.Errorf("leaf = %+v", leaf)
	}
}

func TestCheckUntrusted(t *testing.T) {
	s, pool := server(t)
	addr := strings.TrimPrefix(s.URL, "https://")
	ctx := context.Background()

	res, err := Check(ctx, Options{Address: addr, ServerName: "example.com", Timeout: 5 * time.Second, Roots: x509.NewCertPool()})
	if err != nil || res.Trusted || !strings.Contains(res.VerifyError, "unknown authority") {
		t.Errorf("unknown CA: %+v, %v", res, err)
	}
	res, _ = Check(ctx, Options{Address: addr, ServerName: "other.test", Timeout: 5 * time.Second, Roots: pool})
	if res.Trusted || !strings.Contains(res.VerifyError, "not valid for other.test") {
		t.Errorf("wrong name: %q", res.VerifyError)
	}
	res, _ = Check(ctx, Options{Address: addr, ServerName: "example.com", Timeout: 5 * time.Second, Roots: pool, Now: time.Now().AddDate(200, 0, 0)})
	if res.Trusted || !strings.Contains(res.VerifyError, "expired") || res.DaysLeft >= 0 {
		t.Errorf("expired: %q, days %d", res.VerifyError, res.DaysLeft)
	}
}

func TestCheckConnectError(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer s.Close()
	_, err := Check(context.Background(), Options{Address: strings.TrimPrefix(s.URL, "http://"), Timeout: 5 * time.Second})
	var ce *ConnectError
	if err == nil || !errors.As(err, &ce) {
		t.Errorf("plain HTTP server: err = %v", err)
	}
}
