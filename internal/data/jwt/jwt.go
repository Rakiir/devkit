// Package jwt decodes JSON Web Tokens and verifies their signature with a
// shared secret or a public key.
package jwt

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
	"time"
)

// Token is a decoded JWT.
type Token struct {
	Header    json.RawMessage
	Payload   json.RawMessage
	Alg       string
	signed    string // header.payload, the signing input
	signature []byte
	claims    map[string]any
}

// Parse decodes a compact JWS token ("xxx.yyy.zzz"). A "Bearer " prefix
// and surrounding whitespace are ignored. The signature is not checked.
func Parse(s string) (Token, error) {
	s = strings.TrimSpace(s)
	if len(s) > 7 && strings.EqualFold(s[:7], "bearer ") {
		s = strings.TrimSpace(s[7:])
	}
	parts := strings.Split(s, ".")
	switch {
	case len(parts) == 5:
		return Token{}, errors.New("this is an encrypted token (JWE); it cannot be read without the decryption key")
	case len(parts) != 3:
		return Token{}, fmt.Errorf("a JWT has 3 parts separated by dots; this has %d", len(parts))
	}
	header, err := decodeSegment(parts[0])
	if err != nil {
		return Token{}, fmt.Errorf("header: %w", err)
	}
	payload, err := decodeSegment(parts[1])
	if err != nil {
		return Token{}, fmt.Errorf("payload: %w", err)
	}
	sig, err := decodeB64(parts[2])
	if err != nil {
		return Token{}, fmt.Errorf("signature: %w", err)
	}
	var h struct {
		Alg string `json:"alg"`
	}
	if err := json.Unmarshal(header, &h); err != nil || h.Alg == "" {
		return Token{}, errors.New("header: not a JSON object with an \"alg\"")
	}
	t := Token{Header: header, Payload: payload, Alg: h.Alg, signed: parts[0] + "." + parts[1], signature: sig}
	if err := json.Unmarshal(payload, &t.claims); err != nil {
		return Token{}, errors.New("payload: not a JSON object")
	}
	return t, nil
}

func decodeB64(s string) ([]byte, error) {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
	if err != nil {
		return nil, errors.New("invalid base64url")
	}
	return b, nil
}

func decodeSegment(s string) (json.RawMessage, error) {
	b, err := decodeB64(s)
	if err != nil {
		return nil, err
	}
	if !json.Valid(b) {
		return nil, errors.New("not valid JSON")
	}
	return json.RawMessage(bytes.TrimSpace(b)), nil
}

// Time returns a NumericDate claim such as "exp", if present and valid.
func (t Token) Time(claim string) (time.Time, bool) {
	v, ok := t.claims[claim].(float64)
	if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
		return time.Time{}, false
	}
	sec, frac := math.Modf(v)
	return time.Unix(int64(sec), int64(frac*1e9)).UTC(), true
}

// Validity states.
const (
	Valid       = "valid"
	Expired     = "expired"
	NotYetValid = "not_yet_valid"
)

// Validity checks exp and nbf against now, allowing skew either way.
func (t Token) Validity(now time.Time, skew time.Duration) string {
	if exp, ok := t.Time("exp"); ok && !now.Before(exp.Add(skew)) {
		return Expired
	}
	if nbf, ok := t.Time("nbf"); ok && now.Add(skew).Before(nbf) {
		return NotYetValid
	}
	return Valid
}

// Algorithms lists the signature algorithms Verify supports.
var Algorithms = []string{"HS256", "HS384", "HS512", "RS256", "RS384", "RS512", "PS256", "PS384", "PS512", "ES256", "ES384", "ES512", "EdDSA"}

func hashFor(alg string) (crypto.Hash, bool) {
	switch alg[len(alg)-3:] {
	case "256":
		return crypto.SHA256, true
	case "384":
		return crypto.SHA384, true
	case "512":
		return crypto.SHA512, true
	}
	return 0, false
}

// Verify checks the signature with key: a PEM public key or certificate
// for RS, PS, ES and EdDSA, or the shared secret for HS. A key of the wrong
// kind for the token's algorithm is refused, which blocks the classic
// "HS256 signed with the RSA public key" confusion.
func (t Token) Verify(key []byte) error {
	alg := t.Alg
	if alg == "none" {
		return errors.New(`the token is unsigned (alg "none")`)
	}
	pub, isPEM, err := parsePublicKey(key)
	if err != nil {
		return err
	}
	if strings.HasPrefix(alg, "HS") {
		if isPEM {
			return fmt.Errorf("%s needs the shared secret, but the key file holds a PEM key", alg)
		}
		h, ok := hashFor(alg)
		if !ok {
			return fmt.Errorf("unsupported algorithm %q", alg)
		}
		mac := hmac.New(h.New, key)
		mac.Write([]byte(t.signed))
		if !hmac.Equal(mac.Sum(nil), t.signature) {
			return errors.New("signature does not match")
		}
		return nil
	}
	if !isPEM {
		return fmt.Errorf("%s needs a PEM public key or certificate", alg)
	}
	digest := func(h crypto.Hash) []byte {
		hh := h.New()
		hh.Write([]byte(t.signed))
		return hh.Sum(nil)
	}
	bad := errors.New("signature does not match")
	switch {
	case strings.HasPrefix(alg, "RS"), strings.HasPrefix(alg, "PS"):
		k, ok := pub.(*rsa.PublicKey)
		h, hok := hashFor(alg)
		if !ok || !hok {
			return fmt.Errorf("%s needs an RSA key", alg)
		}
		if alg[0] == 'R' {
			if rsa.VerifyPKCS1v15(k, h, digest(h), t.signature) != nil {
				return bad
			}
			return nil
		}
		if rsa.VerifyPSS(k, h, digest(h), t.signature, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthAuto}) != nil {
			return bad
		}
		return nil
	case strings.HasPrefix(alg, "ES"):
		k, ok := pub.(*ecdsa.PublicKey)
		h, hok := hashFor(alg)
		if !ok || !hok {
			return fmt.Errorf("%s needs an ECDSA key", alg)
		}
		size := (k.Curve.Params().BitSize + 7) / 8
		if len(t.signature) != 2*size {
			return bad
		}
		r := new(big.Int).SetBytes(t.signature[:size])
		s := new(big.Int).SetBytes(t.signature[size:])
		if !ecdsa.Verify(k, digest(h), r, s) {
			return bad
		}
		return nil
	case alg == "EdDSA" || alg == "Ed25519":
		k, ok := pub.(ed25519.PublicKey)
		if !ok {
			return fmt.Errorf("%s needs an Ed25519 key", alg)
		}
		if !ed25519.Verify(k, []byte(t.signed), t.signature) {
			return bad
		}
		return nil
	}
	return fmt.Errorf("unsupported algorithm %q (supported: %s)", alg, strings.Join(Algorithms, ", "))
}

// parsePublicKey reads a PEM public key or certificate. isPEM is false when
// key is not PEM at all (a shared secret).
func parsePublicKey(key []byte) (pub any, isPEM bool, err error) {
	block, _ := pem.Decode(key)
	if block == nil {
		return nil, false, nil
	}
	switch block.Type {
	case "PUBLIC KEY":
		pub, err = x509.ParsePKIXPublicKey(block.Bytes)
	case "RSA PUBLIC KEY":
		pub, err = x509.ParsePKCS1PublicKey(block.Bytes)
	case "CERTIFICATE":
		var c *x509.Certificate
		if c, err = x509.ParseCertificate(block.Bytes); err == nil {
			pub = c.PublicKey
		}
	default:
		if strings.Contains(block.Type, "PRIVATE") {
			return nil, true, errors.New("the key file holds a private key; give the public key instead")
		}
		return nil, true, fmt.Errorf("unsupported PEM block %q", block.Type)
	}
	if err != nil {
		return nil, true, fmt.Errorf("cannot read the public key: %w", err)
	}
	return pub, true, nil
}
