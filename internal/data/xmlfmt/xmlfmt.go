// Package xmlfmt validates and pretty-prints XML. Comments, processing
// instructions, the DOCTYPE and namespace prefixes are kept.
package xmlfmt

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Options control Format.
type Options struct {
	Indent  string // per level, such as "  " or "\t"
	Compact bool   // remove whitespace between elements instead
}

type nodeKind int

const (
	element nodeKind = iota
	text
	comment
	procInst
	directive
)

type node struct {
	kind     nodeKind
	name     string
	attrs    []xml.Attr
	value    string // text, comment, instruction or directive
	children []*node
}

// SyntaxError reports invalid XML with a 1-based line.
type SyntaxError struct {
	Line int
	Msg  string
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("invalid XML at line %d: %s", e.Line, e.Msg)
}

// ErrEmpty is returned for input without a root element.
var ErrEmpty = errors.New("no XML element in input")

func qname(n xml.Name) string {
	if n.Space != "" {
		return n.Space + ":" + n.Local
	}
	return n.Local
}

// parse reads data into a list of top-level nodes holding one element.
func parse(data []byte) ([]*node, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	var (
		top   []*node
		stack []*node
		roots int
	)
	add := func(n *node) {
		if len(stack) > 0 {
			p := stack[len(stack)-1]
			p.children = append(p.children, n)
		} else {
			top = append(top, n)
		}
	}
	for {
		line, _ := dec.InputPos()
		tok, err := dec.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			var se *xml.SyntaxError
			if errors.As(err, &se) {
				return nil, &SyntaxError{Line: se.Line, Msg: se.Msg}
			}
			return nil, &SyntaxError{Line: line, Msg: err.Error()}
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if len(stack) == 0 {
				roots++
				if roots > 1 {
					return nil, &SyntaxError{Line: line, Msg: "more than one root element"}
				}
			}
			seen := map[string]bool{}
			for _, a := range t.Attr {
				if seen[qname(a.Name)] {
					return nil, &SyntaxError{Line: line, Msg: fmt.Sprintf("attribute %q repeated", qname(a.Name))}
				}
				seen[qname(a.Name)] = true
			}
			n := &node{kind: element, name: qname(t.Name), attrs: append([]xml.Attr(nil), t.Attr...)}
			add(n)
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) == 0 || stack[len(stack)-1].name != qname(t.Name) {
				return nil, &SyntaxError{Line: line, Msg: fmt.Sprintf("unexpected end element </%s>", qname(t.Name))}
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			s := string(t)
			if len(stack) == 0 {
				if strings.TrimSpace(s) != "" {
					return nil, &SyntaxError{Line: line, Msg: "text outside the root element"}
				}
				continue
			}
			add(&node{kind: text, value: s})
		case xml.Comment:
			add(&node{kind: comment, value: string(t)})
		case xml.ProcInst:
			add(&node{kind: procInst, name: t.Target, value: string(t.Inst)})
		case xml.Directive:
			add(&node{kind: directive, value: string(t)})
		}
	}
	if len(stack) > 0 {
		line, _ := dec.InputPos()
		return nil, &SyntaxError{Line: line, Msg: fmt.Sprintf("element <%s> is not closed", stack[len(stack)-1].name)}
	}
	if roots == 0 {
		return nil, ErrEmpty
	}
	return top, nil
}

// Validate checks that data is well-formed XML with one root element.
func Validate(data []byte) error {
	_, err := parse(data)
	return err
}

// Format pretty-prints (or compacts) data. Text inside an element that
// also holds text is kept as it is, so mixed content is not changed.
func Format(data []byte, opts Options) ([]byte, error) {
	top, err := parse(data)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	p := printer{b: &b, indent: opts.Indent, compact: opts.Compact}
	for i, n := range top {
		if i > 0 && !opts.Compact {
			b.WriteByte('\n')
		}
		p.node(n, 0)
	}
	b.WriteByte('\n')
	return []byte(b.String()), nil
}

type printer struct {
	b       *strings.Builder
	indent  string
	compact bool
}

func (p *printer) pad(depth int) {
	if p.compact {
		return
	}
	p.b.WriteString(strings.Repeat(p.indent, depth))
}

func (p *printer) node(n *node, depth int) {
	switch n.kind {
	case text:
		p.b.WriteString(escapeText(n.value))
	case comment:
		p.b.WriteString("<!--" + n.value + "-->")
	case procInst:
		p.b.WriteString("<?" + n.name)
		if n.value != "" {
			p.b.WriteString(" " + n.value)
		}
		p.b.WriteString("?>")
	case directive:
		p.b.WriteString("<!" + n.value + ">")
	case element:
		p.element(n, depth)
	}
}

func (p *printer) element(n *node, depth int) {
	p.b.WriteString("<" + n.name)
	for _, a := range n.attrs {
		p.b.WriteString(" " + qname(a.Name) + `="` + escapeAttr(a.Value) + `"`)
	}
	children := n.children
	mixed := false
	for _, c := range children {
		if c.kind == text && strings.TrimSpace(c.value) != "" {
			mixed = true
			break
		}
	}
	if !mixed { // drop indentation whitespace
		var kept []*node
		for _, c := range children {
			if c.kind != text {
				kept = append(kept, c)
			}
		}
		children = kept
	}
	if len(children) == 0 {
		p.b.WriteString("/>")
		return
	}
	p.b.WriteString(">")
	if mixed {
		for _, c := range children {
			p.inline(c)
		}
	} else {
		for _, c := range children {
			if !p.compact {
				p.b.WriteByte('\n')
			}
			p.pad(depth + 1)
			p.node(c, depth+1)
		}
		if !p.compact {
			p.b.WriteByte('\n')
		}
		p.pad(depth)
	}
	p.b.WriteString("</" + n.name + ">")
}

// inline writes a node exactly, without adding whitespace.
func (p *printer) inline(n *node) {
	if n.kind != element {
		p.node(n, 0)
		return
	}
	p.b.WriteString("<" + n.name)
	for _, a := range n.attrs {
		p.b.WriteString(" " + qname(a.Name) + `="` + escapeAttr(a.Value) + `"`)
	}
	if len(n.children) == 0 {
		p.b.WriteString("/>")
		return
	}
	p.b.WriteString(">")
	for _, c := range n.children {
		p.inline(c)
	}
	p.b.WriteString("</" + n.name + ">")
}

var (
	textEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\r", "&#xD;")
	attrEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", `"`, "&quot;", "\n", "&#xA;", "\r", "&#xD;", "\t", "&#x9;")
)

func escapeText(s string) string { return textEscaper.Replace(s) }
func escapeAttr(s string) string { return attrEscaper.Replace(s) }
