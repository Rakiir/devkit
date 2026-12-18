package codec

import (
	"bytes"
	"strings"
	"testing"
)

func TestEncodeBase64(t *testing.T) {
	data := []byte{0xfb, 0xff, 0xbf, 'h', 'i'}
	tests := []struct {
		o    Base64Options
		want string
	}{
		{Base64Options{}, "+/+/aGk="},
		{Base64Options{URL: true}, "-_-_aGk="},
		{Base64Options{NoPad: true}, "+/+/aGk"},
		{Base64Options{URL: true, NoPad: true}, "-_-_aGk"},
	}
	for _, tt := range tests {
		if got := EncodeBase64(data, tt.o); got != tt.want {
			t.Errorf("%+v: got %q, want %q", tt.o, got, tt.want)
		}
	}
	if got := EncodeBase64(nil, Base64Options{}); got != "" {
		t.Errorf("empty input: got %q", got)
	}
}

func TestDecodeBase64(t *testing.T) {
	want := []byte{0xfb, 0xff, 0xbf, 'h', 'i'}
	for _, in := range []string{"+/+/aGk=", "+/+/aGk", "-_-_aGk=", "-_-_aGk", "+/+/\naGk=\n", " +/+/ aGk= \r\n"} {
		got, err := DecodeBase64(in)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("DecodeBase64(%q) = %v, %v", in, got, err)
		}
	}
	if got, err := DecodeBase64(""); err != nil || len(got) != 0 {
		t.Errorf("empty: %v, %v", got, err)
	}
}

func TestDecodeBase64Errors(t *testing.T) {
	tests := map[string]string{
		"aGk*":  `unexpected character '*' at position 4`,
		"a":     "truncated",
		"+/-_":  "unexpected character '+'",
		"aG=k=": "unexpected character '='",
	}
	for in, want := range tests {
		_, err := DecodeBase64(in)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("DecodeBase64(%q) error = %v, want it to contain %q", in, err, want)
		}
	}
}

func TestURL(t *testing.T) {
	const in = "a b&c=d/é?+@"
	tests := []struct {
		m    URLMode
		want string
	}{
		{Component, "a%20b%26c%3Dd%2F%C3%A9%3F%2B%40"},
		{Form, "a+b%26c%3Dd%2F%C3%A9%3F%2B%40"},
		{Path, "a%20b&c=d%2F%C3%A9%3F+@"},
	}
	for _, tt := range tests {
		got := EncodeURL(in, tt.m)
		if got != tt.want {
			t.Errorf("EncodeURL(%s) = %q, want %q", tt.m, got, tt.want)
		}
		back, err := DecodeURL(got, tt.m)
		if err != nil || back != in {
			t.Errorf("DecodeURL(%s) = %q, %v; want round trip", tt.m, back, err)
		}
	}
}

func TestDecodeURLPlus(t *testing.T) {
	if got, _ := DecodeURL("a+b%20c", Form); got != "a b c" {
		t.Errorf("form: %q", got)
	}
	if got, _ := DecodeURL("a+b%20c", Component); got != "a+b c" {
		t.Errorf("component: %q", got)
	}
}

func TestDecodeURLErrors(t *testing.T) {
	for _, in := range []string{"%", "%zz", "abc%4"} {
		if _, err := DecodeURL(in, Component); err == nil {
			t.Errorf("DecodeURL(%q) should fail", in)
		}
	}
}

func TestParseURLMode(t *testing.T) {
	for in, want := range map[string]URLMode{"": Component, "FORM": Form, "path": Path} {
		if got, err := ParseURLMode(in); err != nil || got != want {
			t.Errorf("ParseURLMode(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := ParseURLMode("query"); err == nil {
		t.Error("expected error")
	}
}
