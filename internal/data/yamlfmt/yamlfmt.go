// Package yamlfmt validates and reformats YAML, converts it to JSON, and
// converts JSON to YAML. Comments, key order and anchors are kept.
package yamlfmt

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Options control Format.
type Options struct {
	Indent   int  // spaces per level (YAML output); 2 when zero
	SortKeys bool // sort mapping keys
	JSON     bool // write JSON instead of YAML
	Compact  bool // with JSON, one line per document
}

// ErrEmpty is returned for input with no YAML document.
var ErrEmpty = errors.New("no YAML document in input")

// Documents parses every document in data.
func Documents(data []byte) ([]*yaml.Node, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var docs []*yaml.Node
	for {
		var n yaml.Node
		err := dec.Decode(&n)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, syntaxError(err)
		}
		docs = append(docs, &n)
	}
	if len(docs) == 0 {
		return nil, ErrEmpty
	}
	return docs, nil
}

func syntaxError(err error) error {
	msg := strings.TrimPrefix(err.Error(), "yaml: ")
	return fmt.Errorf("invalid YAML: %s", msg)
}

// Validate returns the number of documents in data.
func Validate(data []byte) (int, error) {
	docs, err := Documents(data)
	return len(docs), err
}

// looksLikeJSON reports whether data starts like a JSON object or array.
func looksLikeJSON(data []byte) bool {
	t := bytes.TrimLeft(data, " \t\r\n\ufeff")
	return len(t) > 0 && (t[0] == '{' || t[0] == '[')
}

// Format reformats data. YAML input keeps its comments and the styles of
// its values; JSON input becomes block-style YAML with quotes only where
// they are needed.
func Format(data []byte, opts Options) ([]byte, error) {
	docs, err := Documents(data)
	if err != nil {
		return nil, err
	}
	if opts.SortKeys {
		for _, d := range docs {
			sortKeys(d)
		}
	}
	if opts.JSON {
		return toJSON(docs, opts.Compact)
	}
	if looksLikeJSON(data) {
		for _, d := range docs {
			blockStyle(d)
		}
	}
	indent := opts.Indent
	if indent <= 0 {
		indent = 2
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(indent)
	for _, d := range docs {
		if err := enc.Encode(d); err != nil {
			return nil, err
		}
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// blockStyle turns flow collections into block style and removes quotes
// that a YAML reader does not need, including YAML 1.1 readers that take
// "yes" or "on" for booleans.
func blockStyle(n *yaml.Node) {
	n.Style &^= yaml.FlowStyle
	if n.Kind == yaml.ScalarNode && n.Tag == "!!str" && n.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0 && plainIsSafe(n.Value) {
		n.Style &^= yaml.DoubleQuotedStyle | yaml.SingleQuotedStyle
	}
	for _, c := range n.Content {
		blockStyle(c)
	}
}

// plainIsSafe reports whether the encoder writes s without quotes when it
// encodes a Go string, which it only does when no reader would see another
// type.
func plainIsSafe(s string) bool {
	out, err := yaml.Marshal(s)
	if err != nil || len(out) == 0 {
		return false
	}
	return !strings.ContainsRune(`"'|>`, rune(out[0]))
}

func sortKeys(n *yaml.Node) {
	if n.Kind == yaml.MappingNode && len(n.Content) >= 4 {
		type pair struct{ k, v *yaml.Node }
		pairs := make([]pair, len(n.Content)/2)
		for i := range pairs {
			pairs[i] = pair{n.Content[2*i], n.Content[2*i+1]}
		}
		sort.SliceStable(pairs, func(i, j int) bool { return pairs[i].k.Value < pairs[j].k.Value })
		for i, p := range pairs {
			n.Content[2*i], n.Content[2*i+1] = p.k, p.v
		}
	}
	for _, c := range n.Content {
		sortKeys(c)
	}
}

func toJSON(docs []*yaml.Node, compact bool) ([]byte, error) {
	var buf bytes.Buffer
	for _, d := range docs {
		var raw bytes.Buffer
		if err := writeJSON(&raw, d, 0); err != nil {
			return nil, err
		}
		if compact {
			buf.Write(raw.Bytes())
		} else if err := json.Indent(&buf, raw.Bytes(), "", "  "); err != nil {
			return nil, err
		}
		buf.WriteByte('\n')
	}
	return buf.Bytes(), nil
}

// maxDepth guards against alias loops ("billion laughs" style input).
const maxDepth = 1000

// writeJSON writes n as compact JSON, keeping mapping order.
func writeJSON(w *bytes.Buffer, n *yaml.Node, depth int) error {
	if depth > maxDepth {
		return errors.New("document is nested too deeply (or has an alias loop)")
	}
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) == 0 {
			w.WriteString("null")
			return nil
		}
		return writeJSON(w, n.Content[0], depth+1)
	case yaml.AliasNode:
		return writeJSON(w, n.Alias, depth+1)
	case yaml.SequenceNode:
		w.WriteByte('[')
		for i, c := range n.Content {
			if i > 0 {
				w.WriteByte(',')
			}
			if err := writeJSON(w, c, depth+1); err != nil {
				return err
			}
		}
		w.WriteByte(']')
		return nil
	case yaml.MappingNode:
		pairs, err := mappingPairs(n, depth)
		if err != nil {
			return err
		}
		w.WriteByte('{')
		for i, p := range pairs {
			if i > 0 {
				w.WriteByte(',')
			}
			k, _ := json.Marshal(p.key)
			w.Write(k)
			w.WriteByte(':')
			if err := writeJSON(w, p.value, depth+1); err != nil {
				return err
			}
		}
		w.WriteByte('}')
		return nil
	case yaml.ScalarNode:
		var v any
		if err := n.Decode(&v); err != nil {
			return fmt.Errorf("line %d: %w", n.Line, err)
		}
		switch x := v.(type) {
		case float64:
			if math.IsNaN(x) || math.IsInf(x, 0) {
				return fmt.Errorf("line %d: %s cannot be represented in JSON", n.Line, n.Value)
			}
		case time.Time:
			v = x.Format(time.RFC3339Nano)
		case []byte:
			v = string(x)
		}
		b, err := marshal(v)
		if err != nil {
			return fmt.Errorf("line %d: %w", n.Line, err)
		}
		w.Write(b)
		return nil
	}
	return fmt.Errorf("line %d: unsupported YAML node", n.Line)
}

func marshal(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n")), nil
}

type pair struct {
	key   string
	value *yaml.Node
}

// mappingPairs returns the key/value pairs of a mapping in order, with
// merge keys ("<<: *base") expanded. Explicit keys win over merged ones.
func mappingPairs(n *yaml.Node, depth int) ([]pair, error) {
	var out []pair
	index := map[string]int{}
	set := func(k string, v *yaml.Node, override bool) {
		if i, ok := index[k]; ok {
			if override {
				out[i].value = v
			}
			return
		}
		index[k] = len(out)
		out = append(out, pair{k, v})
	}
	var merged []pair
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Kind == yaml.ScalarNode && k.Tag == "!!merge" {
			srcs := []*yaml.Node{v}
			if v.Kind == yaml.SequenceNode {
				srcs = v.Content
			}
			for _, s := range srcs {
				if s.Kind == yaml.AliasNode {
					s = s.Alias
				}
				if s.Kind != yaml.MappingNode {
					return nil, fmt.Errorf("line %d: a merge key needs a mapping", k.Line)
				}
				if depth > maxDepth {
					return nil, errors.New("document is nested too deeply (or has an alias loop)")
				}
				ps, err := mappingPairs(s, depth+1)
				if err != nil {
					return nil, err
				}
				merged = append(merged, ps...)
			}
			continue
		}
		key, err := keyString(k)
		if err != nil {
			return nil, err
		}
		set(key, v, true)
	}
	for _, p := range merged {
		set(p.key, p.value, false)
	}
	return out, nil
}

func keyString(k *yaml.Node) (string, error) {
	if k.Kind == yaml.AliasNode {
		k = k.Alias
	}
	if k.Kind != yaml.ScalarNode {
		return "", fmt.Errorf("line %d: JSON keys must be strings, numbers or booleans, not collections", k.Line)
	}
	if k.Tag == "!!null" {
		return "null", nil
	}
	return k.Value, nil
}
