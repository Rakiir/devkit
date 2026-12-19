package diff

import (
	"context"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// apply rebuilds both sides from an edit script.
func apply(edits []Line) (a, b []string) {
	for _, e := range edits {
		if e.Op != Insert {
			a = append(a, e.Text)
		}
		if e.Op != Delete {
			b = append(b, e.Text)
		}
	}
	return a, b
}

func TestLinesRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	words := []string{"a", "b", "c", "d"}
	for i := 0; i < 300; i++ {
		var x, y []string
		for range rng.Intn(15) {
			x = append(x, words[rng.Intn(len(words))])
		}
		for range rng.Intn(15) {
			y = append(y, words[rng.Intn(len(words))])
		}
		edits := Lines(x, y, Exact)
		gx, gy := apply(edits)
		if strings.Join(gx, ",") != strings.Join(x, ",") || strings.Join(gy, ",") != strings.Join(y, ",") {
			t.Fatalf("%v -> %v: edits %v", x, y, edits)
		}
	}
}

func TestLinesMinimal(t *testing.T) {
	edits := Lines(strings.Split("a b c a b b a", " "), strings.Split("c b a b a c", " "), Exact)
	changes := 0
	for _, e := range edits {
		if e.Op != Equal {
			changes++
		}
	}
	if changes != 5 { // the example from Myers' paper has D = 5
		t.Errorf("changes = %d: %v", changes, edits)
	}
}

func TestLinesFallback(t *testing.T) {
	var a, b []string
	for i := range MaxEdits + 10 {
		a = append(a, "a"+strings.Repeat("x", i%7))
		b = append(b, "b"+strings.Repeat("y", i%5))
	}
	edits := Lines(append([]string{"same"}, a...), append([]string{"same"}, b...), Exact)
	if edits[0].Op != Equal || edits[1].Op != Delete || edits[len(edits)-1].Op != Insert {
		t.Error("fallback should keep the common start and replace the rest")
	}
	ga, gb := apply(edits)
	if len(ga) != len(a)+1 || len(gb) != len(b)+1 {
		t.Error("fallback lost lines")
	}
}

func TestSplitLinesAndSpace(t *testing.T) {
	if got := SplitLines([]byte("a\nb\n")); len(got) != 2 || got[1] != "b" {
		t.Errorf("%q", got)
	}
	got := SplitLines([]byte("a\nb"))
	if text, noeol := (Line{Text: got[1]}).Content(); text != "b" || !noeol {
		t.Errorf("no EOL: %q", got)
	}
	if SplitLines(nil) != nil {
		t.Error("empty")
	}
	if !IgnoreSpace("  a\t b ", "a b") || IgnoreSpace("ab", "a b") {
		t.Error("IgnoreSpace")
	}
	if !IsBinary([]byte("x\x00y")) || IsBinary([]byte("text")) {
		t.Error("IsBinary")
	}
}

func TestHunks(t *testing.T) {
	var a []string
	for i := 1; i <= 20; i++ {
		a = append(a, string(rune('a'+i-1)))
	}
	b := append([]string(nil), a...)
	b[1] = "B"                                                // line 2
	b = append(b[:10], append([]string{"new"}, b[10:]...)...) // insert after line 10
	b = b[:len(b)-1]                                          // drop last line
	hunks := Hunks(Lines(a, b, Exact), 3)
	if len(hunks) != 3 {
		t.Fatalf("hunks = %+v", hunks)
	}
	if h := hunks[0].Header(); h != "@@ -1,5 +1,5 @@" {
		t.Errorf("first header %s", h)
	}
	if h := hunks[1].Header(); h != "@@ -8,6 +8,7 @@" {
		t.Errorf("second header %s", h)
	}
	if h := hunks[2].Header(); h != "@@ -17,4 +18,3 @@" {
		t.Errorf("third header %s", h)
	}
	if d, i := Counts(hunks); d != 2 || i != 2 {
		t.Errorf("counts %d %d", d, i)
	}
	// Changes closer than 2*context merge into one hunk.
	if n := len(Hunks(Lines(a, b, Exact), 4)); n != 2 {
		t.Errorf("context 4: %d hunks", n)
	}
	// Adding to an empty file.
	if h := Hunks(Lines(nil, []string{"x"}, Exact), 3); len(h) != 1 || h[0].Header() != "@@ -0,0 +1 @@" {
		t.Errorf("from empty: %+v", h)
	}
}

func write(t *testing.T, root, name, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDirs(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	write(t, a, "same.txt", "x")
	write(t, b, "same.txt", "x")
	write(t, a, "changed.txt", "one")
	write(t, b, "changed.txt", "two")
	write(t, a, "gone/deep/f.txt", "x")
	write(t, b, "new.txt", "x")
	write(t, a, "kind", "file")
	write(t, b, "kind/inner.txt", "dir now")
	write(t, a, "skip/x", "1")
	write(t, b, "skip/x", "2")
	res, err := Dirs(context.Background(), a, b, []string{"skip"}, func(string, error) {})
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{{"changed.txt", Modified, false}, {"gone", Removed, true}, {"kind", TypeChanged, false}, {"new.txt", Added, false}}
	if len(res.Entries) != len(want) {
		t.Fatalf("entries = %+v", res.Entries)
	}
	for i, w := range want {
		if res.Entries[i] != w {
			t.Errorf("entry %d = %+v, want %+v", i, res.Entries[i], w)
		}
	}
	if res.Same != 1 {
		t.Errorf("same = %d", res.Same)
	}
	if _, err := Dirs(context.Background(), a, filepath.Join(b, "nope"), nil, func(string, error) {}); err == nil {
		t.Error("want error for a missing directory")
	}
}

func TestSameFile(t *testing.T) {
	d := t.TempDir()
	big := strings.Repeat("z", 200*1024)
	write(t, d, "a", big)
	write(t, d, "b", big)
	write(t, d, "c", big[:len(big)-1]+"y")
	if same, err := sameFile(filepath.Join(d, "a"), filepath.Join(d, "b")); !same || err != nil {
		t.Errorf("a b: %v %v", same, err)
	}
	if same, _ := sameFile(filepath.Join(d, "a"), filepath.Join(d, "c")); same {
		t.Error("a c should differ")
	}
}
