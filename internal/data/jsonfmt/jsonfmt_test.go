package jsonfmt

import (
	"errors"
	"testing"
)

func TestFormat(t *testing.T) {
	tests := []struct {
		name string
		in   string
		opts Options
		want string
	}{
		{"indent", `{"b":1,"a":[1,2]}`, Options{Indent: "  "}, "{\n  \"b\": 1,\n  \"a\": [\n    1,\n    2\n  ]\n}\n"},
		{"tab", `{"a":1}`, Options{Indent: "\t"}, "{\n\t\"a\": 1\n}\n"},
		{"compact", "{ \"a\" : [ 1 , 2 ] }", Options{Compact: true}, `{"a":[1,2]}` + "\n"},
		{"sort", `{"b":{"d":1,"c":2},"a":0}`, Options{Compact: true, SortKeys: true}, `{"a":0,"b":{"c":2,"d":1}}` + "\n"},
		{"sort keeps numbers", `{"n":12345678901234567890.50}`, Options{Compact: true, SortKeys: true}, `{"n":12345678901234567890.50}` + "\n"},
		{"sort keeps html", `{"h":"<a&b>"}`, Options{Compact: true, SortKeys: true}, `{"h":"<a&b>"}` + "\n"},
		{"ndjson", "{\"a\":1}\n{\"a\":2}\n", Options{Compact: true}, "{\"a\":1}\n{\"a\":2}\n"},
		{"scalar", `  "x"  `, Options{Indent: "  "}, "\"x\"\n"},
		{"unicode", `{"é":"日本"}`, Options{Compact: true}, `{"é":"日本"}` + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Format([]byte(tt.in), tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("got %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestSyntaxErrors(t *testing.T) {
	tests := []struct {
		in        string
		line, col int
	}{
		{`{"a":1,}`, 1, 8},
		{"{\n  \"a\": 1\n  \"b\": 2\n}", 3, 3},
		{`[1, 2`, 1, 6},
		{"{\"é\": x}", 1, 7},
		{`{"a":1} x`, 1, 9},
	}
	for _, tt := range tests {
		_, err := Format([]byte(tt.in), Options{})
		var se *SyntaxError
		if !errors.As(err, &se) {
			t.Errorf("%q: expected SyntaxError, got %v", tt.in, err)
			continue
		}
		if se.Line != tt.line || se.Column != tt.col {
			t.Errorf("%q: got line %d col %d (%v), want %d:%d", tt.in, se.Line, se.Column, se, tt.line, tt.col)
		}
	}
}

func TestValidate(t *testing.T) {
	if n, err := Validate([]byte("1 2 [3]")); err != nil || n != 3 {
		t.Errorf("Validate = %d, %v", n, err)
	}
	for _, in := range []string{"", "  \n"} {
		if _, err := Validate([]byte(in)); !errors.Is(err, ErrEmpty) {
			t.Errorf("Validate(%q) = %v, want ErrEmpty", in, err)
		}
	}
}
