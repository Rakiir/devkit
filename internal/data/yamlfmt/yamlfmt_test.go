package yamlfmt

import (
	"strings"
	"testing"
)

func TestFormatKeepsCommentsAndStyle(t *testing.T) {
	in := "# config\nname:   app   # the name\nports: [80, 443]\nenv:\n    - 'prod'\n"
	out, err := Format([]byte(in), Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := "# config\nname: app # the name\nports: [80, 443]\nenv:\n  - 'prod'\n"
	if string(out) != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
	out, _ = Format([]byte(in), Options{Indent: 4})
	if !strings.Contains(string(out), "\n    - 'prod'") {
		t.Errorf("indent 4:\n%s", out)
	}
}

func TestFormatFromJSON(t *testing.T) {
	in := `{"b": "yes", "a": [1, "2", null, "on"], "c": {"d": "x y", "e": "#x"}}`
	out, err := Format([]byte(in), Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := "b: \"yes\"\na:\n  - 1\n  - \"2\"\n  - null\n  - \"on\"\nc:\n  d: x y\n  e: \"#x\"\n"
	if string(out) != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
	out, _ = Format([]byte(in), Options{SortKeys: true})
	if !strings.HasPrefix(string(out), "a:\n") {
		t.Errorf("sorted:\n%s", out)
	}
}

func TestToJSON(t *testing.T) {
	in := `base: &base
  host: localhost
  port: 5432
prod:
  <<: *base
  host: db.example.com
  ratio: 0.5
  when: 2026-01-02
  tags: [a, b]
  empty:
  1: numeric key
---
second: true
`
	out, err := Format([]byte(in), Options{JSON: true, Compact: true})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"base":{"host":"localhost","port":5432},"prod":{"host":"db.example.com","ratio":0.5,"when":"2026-01-02T00:00:00Z","tags":["a","b"],"empty":null,"1":"numeric key","port":5432}}` + "\n" + `{"second":true}` + "\n"
	if string(out) != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
	out, _ = Format([]byte("a: [1]\n"), Options{JSON: true})
	if string(out) != "{\n  \"a\": [\n    1\n  ]\n}\n" {
		t.Errorf("indented: %q", out)
	}
	if _, err := Format([]byte("x: .nan\n"), Options{JSON: true}); err == nil {
		t.Error("NaN should not convert")
	}
	if _, err := Format([]byte("? [a]\n: b\n"), Options{JSON: true}); err == nil {
		t.Error("collection keys should not convert")
	}
}

func TestErrors(t *testing.T) {
	if _, err := Validate([]byte("a: 1\nb: [2\n")); err == nil || !strings.HasPrefix(err.Error(), "invalid YAML: line") {
		t.Errorf("err = %v", err)
	}
	if _, err := Validate([]byte("  \n# only a comment\n")); err != ErrEmpty {
		t.Errorf("empty: %v", err)
	}
	if n, err := Validate([]byte("a: 1\n---\nb: 2\n")); n != 2 || err != nil {
		t.Errorf("two docs: %d %v", n, err)
	}
}
