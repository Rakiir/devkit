package xmlfmt

import (
	"strings"
	"testing"
)

func TestFormat(t *testing.T) {
	in := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE note>
<!-- top -->
<ns:root xmlns:ns="urn:x" a="1 &amp; 2"><item id="x">text &lt;here&gt;</item>
<empty></empty>   <p>Hello <b>bold</b> world</p><![CDATA[a<b]]></ns:root>`
	out, err := Format([]byte(in), Options{Indent: "  "})
	if err != nil {
		t.Fatal(err)
	}
	// The CDATA section is text directly in the root, which makes the root
	// mixed content, so it is kept as it is.
	if !strings.Contains(string(out), `<ns:root xmlns:ns="urn:x" a="1 &amp; 2"><item id="x">text &lt;here&gt;</item>`) {
		t.Errorf("mixed root:\n%s", out)
	}

	if !strings.HasPrefix(string(out), "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<!DOCTYPE note>\n<!-- top -->\n<ns:root") {
		t.Errorf("prolog:\n%s", out)
	}

	in = `<root><a><b>1</b><c/></a><!-- note --><d x="y"/></root>`
	out, _ = Format([]byte(in), Options{Indent: "  "})
	want := "<root>\n  <a>\n    <b>1</b>\n    <c/>\n  </a>\n  <!-- note -->\n  <d x=\"y\"/>\n</root>\n"
	if string(out) != want {
		t.Errorf("got:\n%s\nwant:\n%s", out, want)
	}
	out, _ = Format([]byte(want), Options{Compact: true})
	if string(out) != "<root><a><b>1</b><c/></a><!-- note --><d x=\"y\"/></root>\n" {
		t.Errorf("compact: %q", out)
	}
	out, _ = Format([]byte(`<r a="line1&#xA;line2"><t>a
b</t></r>`), Options{Indent: "\t"})
	if string(out) != "<r a=\"line1&#xA;line2\">\n\t<t>a\nb</t>\n</r>\n" {
		t.Errorf("newlines: %q", out)
	}
}

func TestErrors(t *testing.T) {
	for in, want := range map[string]string{
		"<a><b></a>":       "line 1",
		"<a>\n<b>\n</b>":   "not closed",
		"<a/><b/>":         "more than one root",
		"text":             "outside the root",
		"<a>&nbsp;</a>":    "invalid XML",
		"<a x='1' x='2'/>": "invalid XML",
	} {
		err := Validate([]byte(in))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Validate(%q) = %v, want %q", in, err, want)
		}
	}
	if err := Validate([]byte("  <!-- only -->  ")); err != ErrEmpty {
		t.Errorf("empty: %v", err)
	}
	if err := Validate([]byte("<a><b/></a>")); err != nil {
		t.Error(err)
	}
}
