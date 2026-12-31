// Package frontmatter parses and quotes the small YAML subset used by bee's
// markdown frontmatter blocks: mappings, block/flow sequences, nested maps,
// quoted scalars, booleans, integers, and literal block scalars.
package frontmatter

import (
	"bytes"
	"fmt"
	"strings"
)

// scalar carries a parsed scalar plus whether it was unquoted, so decoding can
// apply YAML's plain-scalar rules (null, bool, int) only where appropriate.
type scalar struct {
	val   string
	plain bool
}

type parser struct {
	lines []string
	i     int
}

func parse(data []byte) (any, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	raw := strings.ReplaceAll(string(data), "\r\n", "\n")
	p := &parser{lines: strings.Split(raw, "\n")}
	v, err := p.parseBlock(0)
	if err != nil {
		return nil, err
	}
	p.skipBlank()
	if p.i < len(p.lines) {
		return nil, fmt.Errorf("line %d: unexpected content %q", p.i+1, p.lines[p.i])
	}
	return v, nil
}

func (p *parser) skipBlank() {
	for p.i < len(p.lines) {
		t := strings.TrimSpace(p.lines[p.i])
		if t == "" || strings.HasPrefix(t, "#") {
			p.i++
			continue
		}
		break
	}
}

func (p *parser) lineInfo() (int, string) {
	line := p.lines[p.i]
	return leadingSpaces(line), line[leadingSpaces(line):]
}

func leadingSpaces(s string) int {
	n := 0
	for n < len(s) && s[n] == ' ' {
		n++
	}
	return n
}

func isSeqItem(s string) bool { return s == "-" || strings.HasPrefix(s, "- ") }

func (p *parser) parseBlock(minIndent int) (any, error) {
	p.skipBlank()
	if p.i >= len(p.lines) {
		return nil, nil
	}
	ind, content := p.lineInfo()
	if ind < minIndent {
		return nil, nil
	}
	if isSeqItem(content) {
		return p.parseSeq(ind)
	}
	return p.parseMap(ind)
}

func (p *parser) parseSeq(indent int) ([]any, error) {
	var out []any
	for {
		p.skipBlank()
		if p.i >= len(p.lines) {
			break
		}
		ind, content := p.lineInfo()
		if ind != indent || !isSeqItem(content) {
			break
		}
		lineNo := p.i + 1
		raw := ""
		if len(content) > 1 {
			raw = content[1:]
		}
		rest := strings.TrimLeft(raw, " ")
		offset := len(content) - len(rest) // column where the item content starts
		if rest == "" {
			p.i++
			p.skipBlank()
			if p.i < len(p.lines) {
				if nextInd, _ := p.lineInfo(); nextInd > indent {
					v, err := p.parseBlock(nextInd)
					if err != nil {
						return nil, err
					}
					out = append(out, v)
					continue
				}
			}
			out = append(out, nil)
			continue
		}
		if _, _, ok, err := splitMapping(rest); err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNo, err)
		} else if ok {
			keyIndent := indent + offset
			p.lines[p.i] = strings.Repeat(" ", keyIndent) + rest
			v, err := p.parseMap(keyIndent)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
			continue
		}
		if isBlockIndicator(rest) {
			p.i++
			v, err := p.parseBlockScalar(indent, rest)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", lineNo, err)
			}
			out = append(out, v)
			continue
		}
		v, err := parseInline(rest)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNo, err)
		}
		p.i++
		out = append(out, v)
	}
	return out, nil
}

func (p *parser) parseMap(indent int) (map[string]any, error) {
	m := map[string]any{}
	for {
		p.skipBlank()
		if p.i >= len(p.lines) {
			break
		}
		ind, content := p.lineInfo()
		if ind < indent {
			break
		}
		if ind > indent {
			return nil, fmt.Errorf("line %d: unexpected indentation", p.i+1)
		}
		if isSeqItem(content) {
			break
		}
		lineNo := p.i + 1
		key, val, ok, err := splitMapping(content)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNo, err)
		}
		if !ok {
			return nil, fmt.Errorf("line %d: expected key: value", lineNo)
		}
		p.i++
		if val == "" {
			p.skipBlank()
			if p.i < len(p.lines) {
				nextInd, nextContent := p.lineInfo()
				if nextInd > indent {
					v, err := p.parseBlock(nextInd)
					if err != nil {
						return nil, err
					}
					m[key] = v
					continue
				}
				if nextInd == indent && isSeqItem(nextContent) {
					v, err := p.parseSeq(indent)
					if err != nil {
						return nil, err
					}
					m[key] = v
					continue
				}
			}
			m[key] = nil
			continue
		}
		if isBlockIndicator(val) {
			v, err := p.parseBlockScalar(indent, val)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", lineNo, err)
			}
			m[key] = v
			continue
		}
		v, err := parseInline(val)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNo, err)
		}
		m[key] = v
	}
	return m, nil
}

func isBlockIndicator(s string) bool {
	switch s {
	case "|", "|-", "|+", ">", ">-", ">+":
		return true
	}
	return false
}

func (p *parser) parseBlockScalar(parentIndent int, indicator string) (scalar, error) {
	var lines []string
	contentIndent := -1
	for p.i < len(p.lines) {
		line := p.lines[p.i]
		if strings.TrimSpace(line) == "" {
			lines = append(lines, "")
			p.i++
			continue
		}
		ind := leadingSpaces(line)
		if ind <= parentIndent {
			break
		}
		if contentIndent < 0 || ind < contentIndent {
			contentIndent = ind
		}
		if len(line) >= contentIndent {
			lines = append(lines, line[contentIndent:])
		} else {
			lines = append(lines, "")
		}
		p.i++
	}
	chomp := "clip"
	if strings.HasSuffix(indicator, "-") {
		chomp = "strip"
	}
	if strings.HasSuffix(indicator, "+") {
		chomp = "keep"
	}
	if chomp != "keep" {
		for len(lines) > 0 && lines[len(lines)-1] == "" {
			lines = lines[:len(lines)-1]
		}
	}
	out := strings.Join(lines, "\n")
	if strings.HasPrefix(indicator, ">") {
		out = foldLines(lines)
	}
	if chomp == "strip" || out == "" {
		return scalar{val: out}, nil
	}
	return scalar{val: out + "\n"}, nil
}

func foldLines(lines []string) string {
	var b strings.Builder
	for i, l := range lines {
		if l == "" {
			b.WriteByte('\n')
			continue
		}
		if i > 0 && lines[i-1] != "" {
			b.WriteByte(' ')
		}
		b.WriteString(l)
	}
	return b.String()
}
