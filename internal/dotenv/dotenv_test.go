package dotenv

import (
	"reflect"
	"testing"
)

func TestParse(t *testing.T) {
	text := "\ufeff# comment\n" +
		"PLAIN=value\n" +
		"export EXPORTED = spaced value  \n" +
		"WITH_COMMENT=abc # optional\n" +
		"HASH_IN_VALUE=a#b\n" +
		"SINGLE='lit $x \\n' # note\n" +
		"DOUBLE=\"line1\\nq\\\"uote\"\n" +
		"MULTI=\"first\r\nsecond\"\n" +
		"EMPTY=\n" +
		"KEY_ONLY # optional\n" +
		"\n" +
		"dotted.key=1\n"
	got, err := Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{
		{Key: "PLAIN", Value: "value", Line: 2},
		{Key: "EXPORTED", Value: "spaced value", Line: 3},
		{Key: "WITH_COMMENT", Value: "abc", Comment: "optional", Line: 4},
		{Key: "HASH_IN_VALUE", Value: "a#b", Line: 5},
		{Key: "SINGLE", Value: `lit $x \n`, Comment: "note", Line: 6},
		{Key: "DOUBLE", Value: "line1\nq\"uote", Line: 7},
		{Key: "MULTI", Value: "first\nsecond", Line: 8},
		{Key: "EMPTY", Value: "", Line: 10},
		{Key: "KEY_ONLY", Comment: "optional", Line: 11},
		{Key: "dotted.key", Value: "1", Line: 13},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got:\n%+v\nwant:\n%+v", got, want)
	}
}

func TestParseErrors(t *testing.T) {
	for _, text := range []string{"1BAD=x", "BAD KEY=x", "A=\"open", "A='open", "=x"} {
		if _, err := Parse(text); err == nil {
			t.Errorf("%q: want error", text)
		}
	}
}

func TestErrorsDoNotLeakValues(t *testing.T) {
	_, err := Parse("A=\"supersecret")
	if err == nil {
		t.Fatal("want error")
	}
	if got := err.Error(); got != "line 1: unterminated double quote" {
		t.Errorf("error %q", got)
	}
}
