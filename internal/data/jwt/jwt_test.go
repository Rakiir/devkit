package jwt

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"strings"
	"testing"
	"time"
)

func b64(v any) string {
	b, _ := json.Marshal(v)
	return base64.RawURLEncoding.EncodeToString(b)
}

// sign builds a token; signer gets the signing input.
func sign(alg string, payload map[string]any, signer func([]byte) []byte) string {
	in := b64(map[string]any{"alg": alg, "typ": "JWT"}) + "." + b64(payload)
	return in + "." + base64.RawURLEncoding.EncodeToString(signer([]byte(in)))
}

func digest(h crypto.Hash, in []byte) []byte {
	hh := h.New()
	hh.Write(in)
	return hh.Sum(nil)
}

func pemPublic(t *testing.T, pub any) []byte {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

func TestParse(t *testing.T) {
	tok := sign("HS256", map[string]any{"sub": "42", "exp": 1700000000, "iat": 1699990000.5}, func(in []byte) []byte {
		m := hmac.New(crypto.SHA256.New, []byte("secret"))
		m.Write(in)
		return m.Sum(nil)
	})
	p, err := Parse("Bearer " + tok + "\n")
	if err != nil {
		t.Fatal(err)
	}
	if p.Alg != "HS256" || !strings.Contains(string(p.Payload), `"sub":"42"`) {
		t.Errorf("token = %+v", p)
	}
	if exp, ok := p.Time("exp"); !ok || exp.Unix() != 1700000000 {
		t.Errorf("exp = %v", exp)
	}
	if iat, _ := p.Time("iat"); iat.Nanosecond() != 500000000 {
		t.Errorf("iat = %v", iat)
	}
	if _, ok := p.Time("nbf"); ok {
		t.Error("nbf should be absent")
	}
	now := time.Unix(1700000000, 0)
	if p.Validity(now, 0) != Expired || p.Validity(now.Add(-time.Second), 0) != Valid || p.Validity(now, time.Minute) != Valid {
		t.Error("validity")
	}
	if err := p.Verify([]byte("secret")); err != nil {
		t.Errorf("verify: %v", err)
	}
	if err := p.Verify([]byte("wrong")); err == nil {
		t.Error("wrong secret accepted")
	}

	for in, want := range map[string]string{
		"a.b":            "3 parts",
		"a.b.c.d.e":      "encrypted",
		"!!.e30.":        "header",
		b64(1) + ".e30.": "alg",
		b64(map[string]string{"alg": "HS256"}) + "." + b64([]int{1}) + ".": "payload",
	} {
		if _, err := Parse(in); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%q) = %v, want %q", in, err, want)
		}
	}
}

func TestVerifyAsymmetric(t *testing.T) {
	payload := map[string]any{"sub": "x"}
	rk, _ := rsa.GenerateKey(rand.Reader, 2048)
	ek, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	epub, epriv, _ := ed25519.GenerateKey(rand.Reader)

	rs := sign("RS256", payload, func(in []byte) []byte {
		s, _ := rsa.SignPKCS1v15(rand.Reader, rk, crypto.SHA256, digest(crypto.SHA256, in))
		return s
	})
	ps := sign("PS384", payload, func(in []byte) []byte {
		s, _ := rsa.SignPSS(rand.Reader, rk, crypto.SHA384, digest(crypto.SHA384, in), nil)
		return s
	})
	es := sign("ES256", payload, func(in []byte) []byte {
		r, s, _ := ecdsa.Sign(rand.Reader, ek, digest(crypto.SHA256, in))
		out := make([]byte, 64)
		r.FillBytes(out[:32])
		s.FillBytes(out[32:])
		return out
	})
	ed := sign("EdDSA", payload, func(in []byte) []byte { return ed25519.Sign(epriv, in) })

	rsaPEM, ecPEM, edPEM := pemPublic(t, &rk.PublicKey), pemPublic(t, &ek.PublicKey), pemPublic(t, epub)
	for _, tc := range []struct {
		tok string
		key []byte
		ok  bool
	}{
		{rs, rsaPEM, true}, {ps, rsaPEM, true}, {es, ecPEM, true}, {ed, edPEM, true},
		{rs, ecPEM, false}, {es, rsaPEM, false}, {rs, []byte("secret"), false},
	} {
		p, err := Parse(tc.tok)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Verify(tc.key); (err == nil) != tc.ok {
			t.Errorf("%s: err = %v, want ok=%v", p.Alg, err, tc.ok)
		}
	}

	// Tampered payload.
	parts := strings.Split(rs, ".")
	parts[1] = b64(map[string]any{"sub": "admin"})
	p, _ := Parse(strings.Join(parts, "."))
	if err := p.Verify(rsaPEM); err == nil {
		t.Error("tampered token accepted")
	}

	// HS256 "signed" with the RSA public key must not verify against it.
	hs := sign("HS256", payload, func(in []byte) []byte {
		m := hmac.New(crypto.SHA256.New, rsaPEM)
		m.Write(in)
		return m.Sum(nil)
	})
	p, _ = Parse(hs)
	if err := p.Verify(rsaPEM); err == nil || !strings.Contains(err.Error(), "shared secret") {
		t.Errorf("alg confusion: %v", err)
	}
	// A private key is refused.
	der, _ := x509.MarshalPKCS8PrivateKey(rk)
	priv := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	p, _ = Parse(rs)
	if err := p.Verify(priv); err == nil || !strings.Contains(err.Error(), "private key") {
		t.Errorf("private key: %v", err)
	}
	none := b64(map[string]string{"alg": "none"}) + "." + b64(payload) + "."
	p, _ = Parse(none)
	if err := p.Verify([]byte("x")); err == nil || !strings.Contains(err.Error(), "unsigned") {
		t.Errorf("none: %v", err)
	}
}
