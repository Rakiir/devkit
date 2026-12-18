package doctor

import "testing"

func v(s string) Version {
	ver, _ := ParseVersion(s)
	return ver
}

func TestParseVersion(t *testing.T) {
	tests := map[string]string{
		"go version go1.26.0 linux/amd64":      "1.26.0",
		"v20.11.1":                             "20.11.1",
		"Python 3.12.1":                        "3.12.1",
		`openjdk version "21.0.1" 2023-10-17`:  "21.0.1",
		"Docker version 24.0.7, build afdd53b": "24.0.7",
		"git version 2.43.0.windows.1":         "2.43.0",
		"rustc 1.75.0 (82e1608df 2023-12-21)":  "1.75.0",
		"10":                                   "10",
	}
	for in, want := range tests {
		if got, ok := ParseVersion(in); !ok || got.String() != want {
			t.Errorf("%q: got %v %v, want %s", in, got, ok, want)
		}
	}
	if _, ok := ParseVersion("no digits"); ok {
		t.Error("want !ok")
	}
	if _, ok := parseExact("lts/*"); ok {
		t.Error("lts/* is not exact")
	}
	if got, ok := parseExact("v18.2"); !ok || got.String() != "18.2" {
		t.Errorf("parseExact: %v", got)
	}
}

func TestCompareAndPrefix(t *testing.T) {
	if v("1.26.0").Compare(v("1.26")) != 0 || v("1.9").Compare(v("1.10")) != -1 || v("2").Compare(v("1.99.99")) != 1 {
		t.Error("compare")
	}
	if !v("20.11.1").HasPrefix(v("20")) || v("21.0.0").HasPrefix(v("20")) || !v("3.12.4").HasPrefix(v("3.12")) {
		t.Error("prefix")
	}
}

func TestSatisfies(t *testing.T) {
	tests := []struct {
		ver, rng string
		want     bool
	}{
		{"20.1.0", ">=18", true},
		{"16.20.0", ">=18", false},
		{"18.0.0", ">= 18.0.0", true},
		{"20.5.0", "^20.1.0", true},
		{"21.0.0", "^20.1.0", false},
		{"0.2.5", "^0.2.3", true},
		{"0.3.0", "^0.2.3", false},
		{"1.2.9", "~1.2.3", true},
		{"1.3.0", "~1.2.3", false},
		{"20.0.0", "18.x || 20.x", true},
		{"19.0.0", "18.x || 20.x", false},
		{"17.1.0", "16 - 18", true},
		{"18.9.0", "16 - 18", true},
		{"19.0.0", "16 - 18", false},
		{"18.5.0", ">=18 <21", true},
		{"21.0.0", ">=18 <21", false},
		{"20.0.0", "*", true},
		{"20.0.0", "20.0.0", true},
		{"20.0.1", "=20.0.0", false},
		{"18.3.0", ">18.2", true},
		{"18.2.9", ">18.2", false},
		{"18.2.9", "<=18.2", true},
		{"18.3.0", "<=18.2", false},
		{"22.0.0-pre", ">=22.0.0-rc.1", true},
	}
	for _, tt := range tests {
		got, err := Satisfies(v(tt.ver), tt.rng)
		if err != nil || got != tt.want {
			t.Errorf("%s in %q: got %v %v, want %v", tt.ver, tt.rng, got, err, tt.want)
		}
	}
	for _, bad := range []string{"latest", ">=abc", "1.2.3.4"} {
		if _, err := Satisfies(v("1.0.0"), bad); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
}
