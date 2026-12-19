package envdiff

import "testing"

func TestCompare(t *testing.T) {
	a := []Var{{"SAME", "1"}, {"CHANGED", "x"}, {"ONLY_A", ""}, {"DUP", "old"}, {"DUP", "new"}, {"EMPTIED", "v"}}
	b := []Var{{"SAME", "1"}, {"CHANGED", "y"}, {"ONLY_B", "z"}, {"DUP", "new"}, {"EMPTIED", ""}}
	got := Compare(a, b, Options{})
	want := map[string]string{"SAME": Same, "CHANGED": Changed, "ONLY_A": OnlyA, "ONLY_B": OnlyB, "DUP": Same, "EMPTIED": Changed}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for _, c := range got {
		if want[c.Name] != c.Status {
			t.Errorf("%s = %s, want %s", c.Name, c.Status, want[c.Name])
		}
		if c.Name == "EMPTIED" && (!c.EmptyB || c.EmptyA) {
			t.Errorf("EMPTIED flags: %+v", c)
		}
		if c.Name == "ONLY_A" && !c.EmptyA {
			t.Errorf("ONLY_A flags: %+v", c)
		}
	}
	if got[0].Name != "CHANGED" {
		t.Error("not sorted")
	}
	for _, c := range Compare(a, b, Options{KeysOnly: true, IgnoreExtraInB: true}) {
		if c.Status == Changed || c.Status == OnlyB {
			t.Errorf("keys only: %+v", c)
		}
	}
	if c := Compare([]Var{{"Path", "1"}}, []Var{{"PATH", "1"}}, Options{Insensitive: true}); len(c) != 1 || c[0].Status != Same {
		t.Errorf("insensitive: %+v", c)
	}
}

func TestFromEnviron(t *testing.T) {
	got := FromEnviron([]string{"A=1", "B=x=y", "=C:=C:\\", "bad"})
	if len(got) != 2 || got[1].Value != "x=y" {
		t.Errorf("got %+v", got)
	}
}
